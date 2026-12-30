// https://docs.expo.dev/guides/using-eslint/
const { defineConfig } = require("eslint/config");
const expoConfig = require("eslint-config-expo/flat");
const eslintPluginPrettierRecommended = require("eslint-plugin-prettier/recommended");

module.exports = defineConfig([
  expoConfig,
  eslintPluginPrettierRecommended,
  {
    ignores: [
      "dist/*",
      "__generated__",
      "node_modules/*",
      "src/generated-graphql/*",
    ],
  },
  {
    rules: {
      "@typescript-eslint/no-unused-vars": [
        "error",
        {
          argsIgnorePattern: "^_",
        },
      ],
      // React Compiler rules introduced in react-hooks v7 (eslint-config-expo 57).
      // They flag long-standing Animated.Value/ref patterns across the app.
      // Re-enable once those screens are refactored (e.g. to reanimated).
      "react-hooks/refs": "off",
      "react-hooks/immutability": "off",
      "react-hooks/set-state-in-effect": "off",
      // Moving a page that is open further back leaves a still picture of one.
      "no-restricted-properties": [
        "error",
        ...["navigate", "push"].map((property) => ({
          object: "router",
          property,
          message:
            'Open a page with `openPage` from "@/features/navigation/open-page": the router would move one that is already open, which the native stack cannot show.',
        })),
      ],
      // React Native 0.86 moves such a header on the native side alone, and its
      // buttons then drop a press that moves (react/react-native#51763).
      "no-restricted-syntax": [
        "error",
        {
          selector: "JSXAttribute[name.name='stickyHeaderIndices']",
          message:
            'Put the header beside the scroll view, as the `header` of "@/components/dashboard-scroll-view" does: once the page is scrolled, a sticky header ignores a finger that moves.',
        },
        {
          selector:
            "CallExpression > Identifier.callee[name='fetch'], AssignmentPattern > Identifier.right[name='fetch']",
          message:
            'Call `request` from "@/common/request": what `fetch` throws for a lost connection changes with Expo, and a body that breaks off on Android is no error at all.',
        },
        {
          selector:
            "MemberExpression > Identifier.property[name=/^(get(FullYear|Month|Date|Day|Hours|Minutes|TimezoneOffset)|toLocale(Date|Time)String)$/]",
          message:
            "Write a time with `formatTime` from `useTranslations()`: on Android `Date` keeps the time zone the phone had when the app started, and none of these know its 24-hour setting.",
        },
      ],
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["@expo/vector-icons"],
              message:
                'Draw it with `Icon` from "@/components/icon": a screen reader stops at a bare icon, or adds it to a button\'s name, and has nothing to say.',
            },
          ],
          paths: [
            {
              name: "react-native",
              importNames: ["Text"],
              message:
                "Import Text from \"@/components/text\": React Native's own is cut off when the phone's text size changes while the app is open.",
            },
            {
              name: "react-native-safe-area-context",
              importNames: ["SafeAreaView"],
              message:
                'Import SafeAreaView from "@/components/safe-area-view": on Android the library\'s own first shows the page under the status bar.',
            },
            {
              name: "react-native",
              importNames: ["Modal"],
              message:
                'Import Modal from "@/components/modal": React Native\'s own turns the app to portrait on an iPhone.',
            },
            {
              name: "react-native",
              importNames: ["TextInput"],
              message:
                'Import TextInput from "@/components/text-input": React Native\'s own can keep a text size that is gone on an iPhone.',
            },
          ],
        },
      ],
    },
  },
]);
