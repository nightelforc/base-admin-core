import type { OxlintConfig } from 'oxlint';

const vue: OxlintConfig = {
  rules: {
    // 与 ESLint 配置对齐：组件名即便与 HTML 保留标签同名也不报错。
    'vue/no-reserved-component-names': 'off',
    'vue/prefer-import-from-vue': 'error',
  },
};

export { vue };
