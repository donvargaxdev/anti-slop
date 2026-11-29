// Rule 1, static: stylelint-plugin-property blocks box-shadow except in rules
// whose selector matches the floating-element names. Exceptions use selectors
// only, no values.
//
// The package's CommonJS entry exports only `exports.default = [rule]`, which
// stylelint 18 cannot load by name ("plugins to expose a ruleName"), so the
// rule object is passed in directly.
import pluginProperty from 'stylelint-plugin-property';

export default {
  plugins: pluginProperty.default,
  rules: {
    'plugin-property/block-properties': [
      {
        mode: 'block', // required in practice: without it the rule reports "Invalid options object"
        detailedProperties: [
          {
            property: 'box-shadow',
            exceptions: { selectors: [/(popover|dialog|menu|toast|tooltip)/] },
          },
        ],
      },
    ],
  },
};
