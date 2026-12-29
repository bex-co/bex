const { getDefaultConfig } = require("expo/metro-config");

// For a test run: nothing the app does opens a window on the computer that runs
// Metro. The app asks for React Native DevTools from its developer menu, and
// from the notice of a console warning, which app/_layout.tsx leaves out.
if (process.env.EXPO_PUBLIC_BEX_NO_DEVTOOLS === "1") {
  const refuse = async () => {
    throw new Error("EXPO_PUBLIC_BEX_NO_DEVTOOLS=1 keeps the window closed.");
  };
  Object.assign(
    require("@react-native/dev-middleware").unstable_DefaultToolLauncher,
    {
      // Otherwise Metro downloads DevTools and runs it once as it starts.
      prepareDebuggerShell: async () => ({ code: "not_implemented" }),
      launchDebuggerShell: refuse,
      launchDebuggerAppWindow: refuse,
    },
  );
}

module.exports = getDefaultConfig(__dirname);
