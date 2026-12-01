package password

import (
	"strings"
	"testing"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

func testHasher() *Hasher {
	// 测试统一用最低 cost，避免每个用例都付 2^10 轮的开销。
	return NewHasher(Options{Cost: bcrypt.MinCost, MinLength: 8})
}

func TestNewHasherClampsOptions(t *testing.T) {
	if got := NewHasher(Options{Cost: 3}).cost; got != bcrypt.DefaultCost {
		t.Fatalf("cost 3 = %d, want default %d", got, bcrypt.DefaultCost)
	}
	if got := NewHasher(Options{Cost: 32}).cost; got != bcrypt.DefaultCost {
		t.Fatalf("cost 32 = %d, want default %d", got, bcrypt.DefaultCost)
	}
	if got := NewHasher(Options{Cost: 4}).cost; got != 4 {
		t.Fatalf("cost 4 = %d, want 4", got)
	}
	if got := NewHasher(Options{Cost: 16}).cost; got != 16 {
		t.Fatalf("cost 16 = %d, want 16", got)
	}
	// 16 是配置层与 Hasher 共同的上限，17 属于超界，回落默认值。
	if got := NewHasher(Options{Cost: 17}).cost; got != bcrypt.DefaultCost {
		t.Fatalf("cost 17 = %d, want default %d", got, bcrypt.DefaultCost)
	}

	// 配置层允许 6，但 Hasher 会把下限抬到 8：这里锁定当前的兜底行为。
	if err := NewHasher(Options{MinLength: 6}).Validate("Abc123"); err == nil {
		t.Fatal("min length 6 should be raised to 8, short password accepted")
	}
	if err := NewHasher(Options{MinLength: 0}).Validate("Abc123"); err == nil {
		t.Fatal("min length 0 should be raised to 8, short password accepted")
	}
}

func TestValidate(t *testing.T) {
	h := testHasher()

	cases := []struct {
		name    string
		plain   string
		wantErr bool
	}{
		{"empty", "", true},
		{"7 runes", "Abc1234", true},
		{"exactly 8 runes", "Abc12345", false},
		{"no letter", "12345678", true},
		{"no digit", "abcdefgh", true},
		{"cjk counts as letter", "密码12345678", false},
		{"cjk too short", "密码1234", true},
		{"72 bytes", strings.Repeat("a", 71) + "1", false},
		{"73 bytes", strings.Repeat("a", 72) + "1", true},
		{"70 bytes cjk", strings.Repeat("密", 23) + "1", false},
		{"73 bytes cjk", strings.Repeat("密", 24) + "1", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := h.Validate(tc.plain)
			if tc.wantErr && err == nil {
				t.Fatalf("Validate(%q) = nil, want error", tc.plain)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Validate(%q) = %v, want nil", tc.plain, err)
			}
		})
	}
}

func TestHashVerify(t *testing.T) {
	h := testHasher()

	digest, err := h.Hash("Abc12345")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if digest == "Abc12345" {
		t.Fatal("digest equals plaintext")
	}
	if !h.Verify(digest, "Abc12345") {
		t.Fatal("Verify rejected the correct password")
	}
	if h.Verify(digest, "Abc12346") {
		t.Fatal("Verify accepted a wrong password")
	}
	for _, broken := range []string{"", "not-a-hash", "$2a$10$short"} {
		if h.Verify(broken, "Abc12345") {
			t.Fatalf("Verify accepted malformed digest %q", broken)
		}
	}
}

func TestNeedsRehash(t *testing.T) {
	low := NewHasher(Options{Cost: bcrypt.MinCost})
	high := NewHasher(Options{Cost: bcrypt.MinCost + 1})

	lowDigest, err := low.Hash("Abc12345")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if low.NeedsRehash(lowDigest) {
		t.Fatal("same cost reported as needing rehash")
	}
	if !high.NeedsRehash(lowDigest) {
		t.Fatal("lower cost digest not reported as needing rehash")
	}

	// 配置被调低时不降级。
	highDigest, err := high.Hash("Abc12345")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if low.NeedsRehash(highDigest) {
		t.Fatal("higher cost digest should not be downgraded")
	}
	if !low.NeedsRehash("not-a-hash") {
		t.Fatal("malformed digest should be reported as needing rehash")
	}
}

func TestRehash(t *testing.T) {
	low := NewHasher(Options{Cost: bcrypt.MinCost})
	high := NewHasher(Options{Cost: bcrypt.MinCost + 1})

	legacy, err := low.Hash("Abc12345")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !low.Verify(legacy, "Abc12345") {
		t.Fatal("legacy digest does not verify")
	}
	upgraded, err := high.Rehash("Abc12345")
	if err != nil {
		t.Fatalf("Rehash: %v", err)
	}
	cost, err := bcrypt.Cost([]byte(upgraded))
	if err != nil {
		t.Fatalf("read upgraded cost: %v", err)
	}
	if cost != bcrypt.MinCost+1 {
		t.Fatalf("upgraded cost = %d, want %d", cost, bcrypt.MinCost+1)
	}
	if !high.Verify(upgraded, "Abc12345") {
		t.Fatal("upgraded digest does not verify")
	}
	if high.NeedsRehash(upgraded) {
		t.Fatal("upgraded digest still reported as needing rehash")
	}

	// Rehash 不执行策略校验，否则收紧策略后存量用户会被锁在门外。
	strict := NewHasher(Options{Cost: bcrypt.MinCost, MinLength: 12})
	if err := strict.Validate("Abc12345"); err == nil {
		t.Fatal("strict hasher accepted a password below its minimum")
	}
	if _, err := strict.Rehash("Abc12345"); err != nil {
		t.Fatalf("Rehash rejected a legacy password: %v", err)
	}
	if _, err := strict.Rehash(strings.Repeat("a", 73)); err == nil {
		t.Fatal("Rehash accepted a password beyond bcrypt's 72-byte limit")
	}
}

func TestRandom(t *testing.T) {
	h := testHasher()

	for _, length := range []int{8, 16} {
		t.Run("length", func(t *testing.T) {
			first, err := Random(length)
			if err != nil {
				t.Fatalf("Random: %v", err)
			}
			if len(first) != length {
				t.Fatalf("len = %d, want %d", len(first), length)
			}
			if err := h.Validate(first); err != nil {
				t.Fatalf("generated password fails policy: %v", err)
			}

			var hasUpper, hasLower, hasDigit, hasSymbol bool
			for _, r := range first {
				switch {
				case unicode.IsUpper(r):
					hasUpper = true
				case unicode.IsLower(r):
					hasLower = true
				case unicode.IsDigit(r):
					hasDigit = true
				case strings.ContainsRune("!@#$%^&*", r):
					hasSymbol = true
				}
			}
			if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
				t.Fatalf("password %q misses a character class", first)
			}
			if strings.ContainsAny(first, "0O1Il") {
				t.Fatalf("password %q contains an ambiguous character", first)
			}

			second, err := Random(length)
			if err != nil {
				t.Fatalf("Random: %v", err)
			}
			if first == second {
				t.Fatal("two generated passwords are identical")
			}
		})
	}

	short, err := Random(4)
	if err != nil {
		t.Fatalf("Random: %v", err)
	}
	if len(short) != 8 {
		t.Fatalf("len = %d, want 8 after clamping", len(short))
	}
}
