import baseConfig from '../../eslint.config.mjs';

export default [
  ...baseConfig,
  {
    files: ['**/*.ts', '**/*.js'],
    // Override or add rules here
    rules: {},
  },
  {
    files: ['src/ui/**/*.ts'],
    rules: {
      'no-restricted-syntax': [
        'error',
        ...[
          'Literal[value=/ControlOrMeta/]',
          'TemplateElement[value.raw=/ControlOrMeta/]',
        ].map((selector) => ({
          selector,
          message:
            "ControlOrMeta follows the host, not the platform the project's browser reports. " +
            "Press the app's Ctrl/Cmd as `${mod}+…`, with the mod fixture from src/fixtures.ts.",
        })),
      ],
    },
  },
  {
    ignores: ['**/out-tsc', '**/test-output'],
  },
];
