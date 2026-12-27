import js from "@eslint/js";
import eslintReact from "@eslint-react/eslint-plugin";
import { defineConfig, globalIgnores } from "eslint/config";
import jsxA11y from "eslint-plugin-jsx-a11y";
import reactHooks from "eslint-plugin-react-hooks";
import simpleImportSort from "eslint-plugin-simple-import-sort";
import unusedImports from "eslint-plugin-unused-imports";
import globals from "globals";
import tseslint from "typescript-eslint";

const sourceFiles = ["**/*.{js,jsx,ts,tsx}"];
const browserGlobals = {
  ...globals.browser,
  ...globals.es2022,
};
const nodeTestGlobals = {
  ...Object.fromEntries(Object.keys(globals.browser).map((name) => [name, "off"])),
  ...globals.es2022,
  ...globals.node,
};

export default defineConfig([
  globalIgnores([
    ".react-router/**",
    "build/**",
    "coverage/**",
    "node_modules/**",
    "playwright-report/**",
    "test-results/**",
  ]),
  {
    files: sourceFiles,
    languageOptions: {
      ecmaVersion: "latest",
      globals: browserGlobals,
      parserOptions: {
        ecmaFeatures: {
          jsx: true,
        },
      },
      sourceType: "module",
    },
    plugins: {
      "simple-import-sort": simpleImportSort,
      "unused-imports": unusedImports,
    },
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: sourceFiles,
    ...eslintReact.configs["recommended-typescript"],
  },
  {
    files: sourceFiles,
    ...reactHooks.configs.flat.recommended,
  },
  {
    files: sourceFiles,
    ...jsxA11y.flatConfigs.recommended,
    languageOptions: {
      ...jsxA11y.flatConfigs.recommended.languageOptions,
      globals: browserGlobals,
    },
  },
  {
    files: sourceFiles,
    rules: {
      "@typescript-eslint/no-unused-vars": "off",
      "comma-spacing": ["error", { "after": true, "before": false }],
      "no-unused-vars": "off",
      "simple-import-sort/exports": "error",
      "simple-import-sort/imports": [
        "error",
        {
          groups: [
            ["^\\u0000"],
            ["^node:"],
            ["^react$", "^react", "^react-router", "^@?\\w"],
            ["^~/"],
            ["^\\."],
          ],
        },
      ],
      "unused-imports/no-unused-imports": "error",
      "unused-imports/no-unused-vars": [
        "error",
        {
          args: "after-used",
          argsIgnorePattern: "^_",
          caughtErrorsIgnorePattern: "^_",
          varsIgnorePattern: "^_",
        },
      ],
      "react-hooks/set-state-in-effect": "off",
      "@eslint-react/naming-convention-id-name": "off",
      "@eslint-react/naming-convention-ref-name": "off",
      "@eslint-react/no-array-index-key": "off",
      "@eslint-react/no-children-to-array": "off",
      "@eslint-react/no-context-provider": "off",
      "@eslint-react/no-forward-ref": "off",
      "@eslint-react/no-set-state-in-component-did-update": "off",
      "@eslint-react/no-use-context": "off",
      "@eslint-react/set-state-in-effect": "off",
      "@eslint-react/use-state": "off",
    },
  },
  {
    files: [
      "app/**/*.test.{ts,tsx}",
      "app/test/**/*.{ts,tsx}",
      "playwright.config.ts",
      "react-router.config.ts",
      "vite.config.ts",
    ],
    languageOptions: {
      globals: {
        ...browserGlobals,
        ...globals.node,
      },
    },
  },
  {
    files: ["app/**/*.test.ts"],
    ignores: ["app/**/*.dom.test.ts"],
    languageOptions: {
      globals: nodeTestGlobals,
    },
    rules: {
      "no-undef": "error",
      "no-restricted-globals": [
        "error",
        "localStorage",
        "sessionStorage",
        "document",
        "window",
        "navigator",
      ],
    },
  },
]);
