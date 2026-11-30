package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/config"
	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
)

// Server 持有 http.Server 以及必须在进程退出前排空的各后台写入器。
type Server struct {
	http            *http.Server
	log             *slog.Logger
	operations      *middleware.OperationLogger
	shutdownTimeout time.Duration
}

// New 组装服务器。各项超时来自配置，部署时无需重新编译即可调整。
//
// 请求时限以 context 截止时间的形式注入（见 newDeadlineHandler）：响应不经过
// 任何缓冲，处理器与长连接都能自由写入，超时响应由处理器自己决定。
func New(cfg *config.Config, engine *gin.Engine, log *slog.Logger, operations *middleware.OperationLogger) *Server {
	return &Server{
		http: &http.Server{
			Addr:              cfg.HTTP.Addr,
			Handler:           newDeadlineHandler(engine, cfg.HTTP.RequestTimeout, log),
			ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
			ReadTimeout:       cfg.HTTP.ReadTimeout,
			WriteTimeout:      cfg.HTTP.WriteTimeout,
			IdleTimeout:       cfg.HTTP.IdleTimeout,
		},
		log:             log,
		operations:      operations,
		shutdownTimeout: cfg.HTTP.ShutdownTimeout,
	}
}

// Run 提供服务直到 ctx 被取消，随后优雅关闭：在途请求获得配置的宽限期，
// 排队中的审计记录会被刷出。
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		s.log.Info("http server listening", "addr", s.http.Addr)
		if err := s.http.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		s.drain()
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()

	s.log.Info("shutting down http server")
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		s.log.Error("graceful shutdown failed", "error", err)
	}
	s.drain()
	return nil
}

func (s *Server) drain() {
	if s.operations != nil {
		s.operations.Close()
	}
}
