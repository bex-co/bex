import js from "@eslint/js";
import globals from "globals";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import jsxA11yX from "eslint-plugin-jsx-a11y-x";
import tseslint from "typescript-eslint";
import { globalIgnores } from "eslint/config";

const DATE_LANGUAGE_MESSAGE =
  "Format dates in the dashboard language through src/common/lib/format, never the browser's or a fixed locale.";

// A GraphQL error's code is read through one helper (w2/m879): bex-api's
// `extensions.code` turns into the error's HTTP status, a number, as Render's
// is, and the code itself is `extensions.errorCode`.
const GRAPHQL_ERROR_CODE_MESSAGE =
  "Read a GraphQL error's code with graphQLErrorCode (src/common/lib/graphql-error.ts); bex-api's extensions.code is the HTTP status.";
const GRAPHQL_ERROR_CODE_SYNTAX = [
  {
    selector: "MemberExpression[computed=true][property.value='code']",
    message: GRAPHQL_ERROR_CODE_MESSAGE,
  },
  {
    selector:
      "MemberExpression[computed=false][property.name='code']:matches([object.name='extensions'], [object.property.name='extensions'])",
    message: GRAPHQL_ERROR_CODE_MESSAGE,
  },
  {
    selector:
      "VariableDeclarator:has(Identifier[name='extensions']) > ObjectPattern Property[key.name='code']",
    message: GRAPHQL_ERROR_CODE_MESSAGE,
  },
];

// A marked field's reason is read out as it appears, and then only from the
// field itself (w3-routine/392).
const MARKED_FIELD_MESSAGE =
  'A field marked wrong names its reason in aria-describedby, only while it is wrong and beside any help: back in the field, a screen reader otherwise says "invalid" and not why.';

// A reason drawn right beside a field, in the same group, is that field's. One
// further off, as at a form's end, can be the whole form's, and is not read
// here (w3-routine/397).
const CONDITION = ":matches(ConditionalExpression, LogicalExpression)";
const REASON_GROUP = `JSXElement:has(> JSXExpressionContainer:has(> ${CONDITION}:has(> JSXElement[openingElement.name.name='p']:has(> JSXOpeningElement:has(> JSXAttribute[name.name='role'][value.value='alert'])))))`;
const BESIDE_REASON = `:matches(${REASON_GROUP}, ${REASON_GROUP} > JSXExpressionContainer > ${CONDITION})`;

// The syntax dashboard source outside the tests is held to.
const RESTRICTED_SYNTAX = [
  // Nitro's server build drops an import with no bindings, so the page
  // hydrates into React #418 (the SSR gotcha). Stylesheets are exempt.
  {
    selector:
      "ImportDeclaration[specifiers.length=0][importKind!='type'][source.value!=/\\.css$/]",
    message:
      "A side-effect-only import is dropped by Nitro's server build and the page hydrates into React #418; import a value the code uses.",
  },
  // A namespace import of the icon set pulls every icon into the chunk.
  {
    selector:
      "ImportDeclaration[source.value='lucide-react'] > ImportNamespaceSpecifier",
    message:
      "Import the icons you use by name; `import * as` from lucide-react bundles every icon.",
  },
  // A button that empties a search goes with the text, or with the list's "no
  // matches", and leaves the keyboard on no element (w3-routine/338). This
  // reads the handler written in the JSX, and knows a search by its name.
  {
    selector:
      "JSXAttribute[name.name=/^on(Click|Action|Reset|Select)$/] ArrowFunctionExpression:has(CallExpression[callee.name=/search|query|filter|^onChange$/i][arguments.0.value=''], Property[key.name=/^(search|query|q)$/][value.value='']):not(:has(MemberExpression[property.name='focus'], CallExpression[callee.name=/^focus/]))",
    message:
      "This button goes once the search is empty and leaves the keyboard on no element: focus the search box in the same handler. SearchField's own clear button does.",
  },
  // Both buttons go, or turn off, with their own press, and leave the keyboard
  // on no element (w3-routine/343). This reads the handler's name for the one
  // and the button's text for the other.
  {
    selector:
      "JSXAttribute[name.name='onClick'] Identifier[name=/^(on)?(load|fetch)(More|Older|Earlier)$/i]",
    message:
      "Use LoadMore (@/common/components/load-more): it takes the keyboard to the first row that came, where a button of the list's own leaves it on no element.",
  },
  {
    selector:
      "JSXElement[openingElement.name.name=/^button$/i] > JSXExpressionContainer > CallExpression[callee.name='t'][arguments.0.value=/((clear|reset)Filters|filters(Clear|Reset)|(filter|instance)ShowAll)$/i]",
    message:
      "Use ClearFilters (@/common/components/clear-filters): it takes the keyboard to the first filter control, where a plain button leaves it on no element.",
  },
  // Enter in a field presses its form's submit button. Outside a form it does
  // nothing, or acts in the one field that handles it (w3-routine/344).
  {
    selector:
      "JSXElement[openingElement.name.name='DialogContent']:has(JSXOpeningElement[name.name='Input']):not(:has(JSXOpeningElement[name.name=/^(DialogForm|form)$/]))",
    message:
      'Enter does not submit this dialog: put its fields and buttons in DialogForm (@/common/components/ui/dialog), with a type="submit" button.',
  },
  {
    selector:
      "JSXOpeningElement[name.name='Input'] > JSXAttribute[name.name='onKeyDown'] ArrowFunctionExpression:has(BinaryExpression[right.value='Enter']):not(:has(MemberExpression[property.name='preventDefault']))",
    message:
      'Enter submits from this field alone, also while the button is off: put the fields and the button in a form (DialogForm in a dialog), with a type="submit" button.',
  },
  // Button says so itself. In a create page's form the press would pay for
  // what the form makes (w3-routine/351).
  {
    selector:
      "JSXOpeningElement[name.name='button']:not(:has(JSXAttribute[name.name='type'])):not(:has(JSXSpreadAttribute))",
    message:
      'A <button> without a type submits the form around it: give it type="button", or type="submit" where it should.',
  },
  // A component's own props count by their names (`invalid`, `describedBy`), and
  // an icon is no field. A description that never changes is the field's help.
  {
    selector:
      "JSXOpeningElement[name.name!=/Icon$/]:has(> JSXAttribute[name.name=/^(aria-?)?invalid$/i]):not(:has(> JSXAttribute[name.name=/^(aria-?)?describedby$/i]))",
    message: MARKED_FIELD_MESSAGE,
  },
  {
    selector:
      "JSXOpeningElement:has(> JSXAttribute[name.name=/^(aria-?)?invalid$/i]) > JSXAttribute[name.name=/^(aria-?)?describedby$/i]:matches([value.type='Literal'], [value.expression.type=/^(Template)?Literal$/]):not(:has(ConditionalExpression, LogicalExpression, CallExpression))",
    message: MARKED_FIELD_MESSAGE,
  },
  {
    selector: `:matches(${BESIDE_REASON}, ${BESIDE_REASON} > JSXElement[openingElement.name.name='Select']) > JSXElement > JSXOpeningElement[name.name=/^(input|select|textarea|Input|Textarea|AutoTextarea|ShellCommandTextarea|NativeSelect|SelectTrigger|\\w*Combobox)$/]:not(:has(> JSXAttribute[name.name=/^(aria-?)?invalid$/i])):not(:has(> JSXSpreadAttribute))`,
    message:
      "The reason beside this field does not say that it is the field's: mark the field with aria-invalid while the reason shows, and name the reason in aria-describedby. A refusal of the whole form goes outside the field's group.",
  },
  // A date with no locale, or the browser's (undefined, [] or "default").
  {
    selector:
      "CallExpression[callee.property.name=/^toLocale(Date|Time)String$/][arguments.length=0]",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "CallExpression[callee.property.name=/^toLocale(Date|Time)?String$/][arguments.0.type='Identifier'][arguments.0.name='undefined']",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "CallExpression[callee.property.name=/^toLocale(Date|Time)?String$/][arguments.0.type='ArrayExpression']",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "CallExpression[callee.property.name=/^toLocale(Date|Time)?String$/][arguments.0.type='Literal'][arguments.0.value='default']",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "CallExpression[callee.property.name='toLocaleString'][arguments.length=0][callee.object.callee.name='Date']",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "CallExpression[callee.property.name='toLocaleString'][arguments.length=0][callee.object.name=/(date|At)$/i]",
    message: DATE_LANGUAGE_MESSAGE,
  },
  // Intl.DateTimeFormat for display: a fixed locale, the browser's, or none.
  // A bare `Intl.DateTimeFormat().resolvedOptions()` (the viewer's zone)
  // is allowed.
  {
    selector:
      ":matches(NewExpression, CallExpression)[callee.object.name='Intl'][callee.property.name='DateTimeFormat'][arguments.0.type=/^(Literal|ArrayExpression)$/]",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      ":matches(NewExpression, CallExpression)[callee.object.name='Intl'][callee.property.name='DateTimeFormat'][arguments.0.type='Identifier'][arguments.0.name='undefined']",
    message: DATE_LANGUAGE_MESSAGE,
  },
  {
    selector:
      "NewExpression[callee.object.name='Intl'][callee.property.name='DateTimeFormat'][arguments.length=0]",
    message: DATE_LANGUAGE_MESSAGE,
  },
];

/** `no-restricted-imports` options that refuse date-fns' formatting. */
const dateFnsFormatting = (message) => ({
  paths: [
    {
      name: "date-fns",
      importNames: [
        "format",
        "formatDistance",
        "formatDistanceStrict",
        "formatDistanceToNow",
        "formatRelative",
        "intlFormat",
        "lightFormat",
      ],
      message,
    },
  ],
  patterns: [{ group: ["date-fns/locale", "date-fns/locale/*"], message }],
});

export default tseslint.config([
  globalIgnores([
    "dist",
    ".output",
    "coverage",
    "*.config.ts",
    "*.config.js",
    "codegen.ts",
  ]),
  {
    files: ["**/*.{ts,tsx}"],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs.flat["recommended-latest"],
      reactRefresh.configs.vite,
    ],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
        allowDefaultProject: [
          "*.ts",
          "*.tsx",
          "**/*.test.ts",
          "**/*.test.tsx",
          "**/__tests__/**/*.ts",
          "**/__tests__/**/*.tsx",
        ],
      },
    },
    rules: {
      // A route module's Route export wraps its components, and TanStack
      // Router's Vite plugin hot-reloads it, so the factories count as HOCs
      // (react-refresh 0.5 knows only React's own). A route module's other
      // non-component exports still count.
      "react-refresh/only-export-components": [
        "error",
        {
          allowConstantExport: true,
          allowCompoundComponents: true,
          extraHOCs: ["createFileRoute", "createRootRouteWithContext"],
        },
      ],
      "react-hooks/incompatible-library": "off",
      "@typescript-eslint/no-floating-promises": "error",
      "@typescript-eslint/no-unused-vars": [
        "error",
        {
          argsIgnorePattern: "^_",
        },
      ],
    },
  },
  // Static accessibility rules for the app's JSX (w21/m395 t001). The tests'
  // fixtures are not product markup, so they are left out; the rendered output
  // of every page is checked by the axe pass instead (t002).
  {
    files: ["src/**/*.tsx"],
    ignores: ["**/*.test.tsx", "**/__tests__/**"],
    extends: [jsxA11yX.configs.recommended],
    rules: {
      // Moving focus into a dialog or an inline editor the user just opened is
      // focus management, not a page that steals focus on load; only a raw DOM
      // element's autoFocus is checked, as components decide for themselves.
      "jsx-a11y-x/no-autofocus": ["error", { ignoreNonDOM: true }],
    },
  },
  {
    files: ["**/*.test.{ts,tsx}", "**/__tests__/**/*.{ts,tsx}"],
    languageOptions: {
      parserOptions: {
        projectService: false,
      },
    },
    rules: {
      "@typescript-eslint/no-explicit-any": "off",
      // Allow test utilities that modify external state
      "react-hooks/globals": "off",
      "react-hooks/immutability": "off",
      // Disable type-aware rules for test files
      "@typescript-eslint/no-floating-promises": "off",
    },
  },
  // Absolute times read in the dashboard language, never the browser's or a
  // hard-coded one (w4/600): format through src/common/lib/format, or hand
  // the i18n language to Intl explicitly.
  {
    files: ["src/**/*.{ts,tsx}"],
    ignores: [
      "src/common/lib/format/**",
      "src/test/**",
      "**/*.test.{ts,tsx}",
      "**/__tests__/**",
    ],
    rules: {
      "no-restricted-imports": [
        "error",
        dateFnsFormatting(DATE_LANGUAGE_MESSAGE),
      ],
      "no-restricted-syntax": [
        "error",
        ...RESTRICTED_SYNTAX,
        ...GRAPHQL_ERROR_CODE_SYNTAX,
      ],
    },
  },
  // Those helpers are in the entry chunk every page waits for.
  {
    files: ["src/common/lib/format/**/*.ts"],
    ignores: ["**/__tests__/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        dateFnsFormatting(
          "date-fns' formatting brings every token and a whole locale (8 KiB gzip) into the entry chunk. Write the pattern out, or use Intl.",
        ),
      ],
    },
  },
  // The helper itself reads extensions.code, the fallback for a string code.
  {
    files: ["src/common/lib/graphql-error.ts"],
    rules: {
      "no-restricted-syntax": ["error", ...RESTRICTED_SYNTAX],
    },
  },
  // A function stays at complexity 60 or less (w7/m1095): split a component
  // into the parts of the screen it draws before it grows past that. A
  // function kept above it says why on its disable.
  {
    files: ["**/*.{ts,tsx}"],
    ignores: [
      "**/*.test.{ts,tsx}",
      "**/__tests__/**",
      "src/test/**",
      "**/locales/**",
      "src/graphql/**",
      "src/routeTree.gen.ts",
    ],
    rules: {
      complexity: ["error", { max: 60, variant: "modified" }],
    },
  },
  // A disable that suppresses nothing, of any rule, fails the lint: a
  // function split back under 60 sheds its complexity exception with it.
  {
    linterOptions: { reportUnusedDisableDirectives: "error" },
  },
  {
    ignores: ["src/graphql/*.ts", "src/graphql/documents/**"],
  },
]);
