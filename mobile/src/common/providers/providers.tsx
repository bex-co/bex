import type { ReactNode } from "react";
import { StyleSheet } from "react-native";
import { GestureHandlerRootView } from "react-native-gesture-handler";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { ThemeProvider } from "./theme-provider";
import { LanguageProvider } from "./language-provider";
import { FontScaleProvider } from "@/components/text";
import { AuthProvider } from "@/features/auth/auth-provider";
import { SessionCover } from "@/features/auth/session-cover";
import { BexApolloProvider } from "@/common/apollo/apollo-provider";
import { NetworkStateProvider } from "@/common/apollo/network-state";
import { InviteProvider } from "@/features/invites/invite-provider";

export function Providers({ children }: { children: ReactNode }) {
  return (
    <GestureHandlerRootView style={styles.fill}>
      <SafeAreaProvider>
        <FontScaleProvider>
          <LanguageProvider>
            <ThemeProvider>
              <NetworkStateProvider>
                <AuthProvider>
                  <BexApolloProvider>
                    <InviteProvider>
                      <SessionCover>{children}</SessionCover>
                    </InviteProvider>
                  </BexApolloProvider>
                </AuthProvider>
              </NetworkStateProvider>
            </ThemeProvider>
          </LanguageProvider>
        </FontScaleProvider>
      </SafeAreaProvider>
    </GestureHandlerRootView>
  );
}

const styles = StyleSheet.create({ fill: { flex: 1 } });
