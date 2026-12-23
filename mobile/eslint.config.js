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
      // The package root pulls in every icon set, and each one ships its font.
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@expo/vector-icons",
              message:
                'Import the one icon set you use, as in `import Ionicons from "@expo/vector-icons/Ionicons"`: the package root ships every icon font in the app.',
            },
            {
              name: "react-native",
              importNames: ["Text"],
              message:
                "Import Text from \"@/components/text\": React Native's own is cut off when the phone's text size changes while the app is open.",
            },
            {
              name: "react-native",
              importNames: ["Modal"],
              message:
                'Import Modal from "@/components/modal": React Native\'s own turns the app to portrait on an iPhone.',
            },
          ],
        },
      ],
    },
  },
]);
