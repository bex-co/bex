import { ScreenToolbar } from "@/components/screen-toolbar";
import { useEffect, useMemo, useState, type ReactElement } from "react";
import {
  FlatList,
  KeyboardAvoidingView,
  Pressable,
  StyleSheet,
  View,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Modal } from "@/components/modal";
import { Text } from "@/components/text";
import { TextInput } from "@/components/text-input";
import { Icon } from "@/components/icon";
import { useWindowControls } from "@/common/hooks/use-window-controls";
import { useShortWindow } from "@/common/hooks/window-fit";
import { useTheme } from "@/common/theme";
import { ColorTheme } from "@/types/theme-props";
import { filterItems, type SearchableItem } from "./filter";

export type { SearchableItem };

type Props = {
  visible: boolean;
  title: string;
  items: SearchableItem[];
  selectedValue?: string;
  searchPlaceholder: string;
  cancelLabel: string;
  /** Said when no item matches the search. */
  emptyLabel: string;
  /** Drawn when there is no item to search. */
  empty: ReactElement;
  onSelect: (value: string) => void;
  onCancel: () => void;
};

/**
 * A bottom-sheet list with a live substring filter — the searchable counterpart
 * to the wheel {@link Picker}, for long lists (e.g. repositories). Selection is
 * a single row tap; the query resets each time the sheet opens.
 */
export function SearchableListModal({
  visible,
  title,
  items,
  selectedValue,
  searchPlaceholder,
  cancelLabel,
  emptyLabel,
  empty,
  onSelect,
  onCancel,
}: Props) {
  const theme = useTheme().colorTheme;
  const styles = getStyles(theme);
  const insets = useSafeAreaInsets();
  const controls = useWindowControls().top;
  const shortWindow = useShortWindow();
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (visible) setQuery("");
  }, [visible]);

  const filtered = useMemo(() => filterItems(items, query), [items, query]);

  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      onRequestClose={onCancel}
    >
      <KeyboardAvoidingView
        behavior="padding"
        // The sheet's own room for the system's bar goes behind the keyboard.
        keyboardVerticalOffset={-insets.bottom}
        style={styles.overlay}
      >
        <Pressable
          style={[
            styles.backdrop,
            // A keyboard over the window leaves the list the most of what is left.
            controls > 0 && { minHeight: insets.top + controls },
          ]}
          onPress={onCancel}
          accessibilityRole="button"
          accessibilityLabel={cancelLabel}
        />
        <View
          style={[
            styles.sheet,
            {
              paddingBottom: 16 + insets.bottom,
              paddingLeft: insets.left,
              paddingRight: insets.right,
            },
          ]}
        >
          <ScreenToolbar
            inSheet
            title={title}
            left={
              <Pressable
                onPress={onCancel}
                style={styles.close}
                accessibilityRole="button"
                accessibilityLabel={cancelLabel}
              >
                <Icon name="close" size={24} color={theme.foreground} />
              </Pressable>
            }
          />

          <View style={styles.searchBox}>
            <Icon name="search" size={16} color={theme.mutedForeground} />
            <TextInput
              value={query}
              onChangeText={setQuery}
              placeholder={searchPlaceholder}
              placeholderTextColor={theme.mutedForeground}
              autoCapitalize="none"
              autoCorrect={false}
              // The keyboard would cover the whole list.
              autoFocus={!shortWindow}
              style={styles.searchInput}
            />
            {query !== "" ? (
              <Pressable
                onPress={() => setQuery("")}
                hitSlop={8}
                accessibilityRole="button"
                accessibilityLabel={cancelLabel}
              >
                <Icon
                  name="close-circle"
                  size={16}
                  color={theme.mutedForeground}
                />
              </Pressable>
            ) : null}
          </View>

          <FlatList
            data={filtered}
            keyExtractor={(item) => item.value}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="on-drag"
            ListEmptyComponent={
              items.length === 0 ? (
                empty
              ) : (
                <Text style={styles.empty}>{emptyLabel}</Text>
              )
            }
            renderItem={({ item }) => {
              const selected = item.value === selectedValue;
              return (
                <Pressable
                  onPress={() => onSelect(item.value)}
                  accessibilityRole="button"
                  accessibilityState={{ selected }}
                  accessibilityLabel={item.label}
                  style={styles.row}
                >
                  <Text
                    numberOfLines={1}
                    style={[
                      styles.rowText,
                      selected && { color: theme.primary },
                    ]}
                  >
                    {item.label}
                  </Text>
                  {selected ? (
                    <Icon name="checkmark" size={18} color={theme.primary} />
                  ) : null}
                </Pressable>
              );
            }}
          />
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const getStyles = (theme: ColorTheme) =>
  StyleSheet.create({
    overlay: {
      flex: 1,
      backgroundColor: theme.overlay,
      justifyContent: "flex-end",
    },
    backdrop: { flex: 1 },
    sheet: {
      maxHeight: "85%",
      flexShrink: 1,
      backgroundColor: theme.white,
      borderTopLeftRadius: 16,
      borderTopRightRadius: 16,
    },
    close: {
      width: 44,
      minHeight: 44,
      alignItems: "center",
      justifyContent: "center",
    },
    searchBox: {
      flexDirection: "row",
      alignItems: "center",
      gap: 8,
      margin: 16,
      paddingHorizontal: 12,
      height: 40,
      borderRadius: 10,
      backgroundColor: theme.black10,
    },
    searchInput: { flex: 1, fontSize: 16, color: theme.text01 },
    row: {
      flexDirection: "row",
      alignItems: "center",
      justifyContent: "space-between",
      paddingHorizontal: 16,
      paddingVertical: 14,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: theme.black10,
    },
    rowText: { fontSize: 16, color: theme.text01, flexShrink: 1 },
    empty: {
      textAlign: "center",
      color: theme.black80,
      fontSize: 14,
      paddingVertical: 32,
    },
  });
