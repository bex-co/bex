import { ScreenToolbar, TEXT_SIDE } from "@/components/screen-toolbar";
import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  Animated,
  View,
  StyleSheet,
  TouchableOpacity,
  ScrollView,
  Pressable,
  useWindowDimensions,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Label } from "@/components/label";
import { Modal } from "@/components/modal";
import { Text } from "@/components/text";
import { headerActionStyle, useTheme } from "@/common/theme";
import { ColorTheme } from "@/types/theme-props";

const ITEM_HEIGHT = 50;
const VISIBLE_ITEMS = 5;
const WHEEL_HEIGHT = ITEM_HEIGHT * VISIBLE_ITEMS;

type PickerItem = {
  label: string;
  value: string;
  icon?: React.ReactNode;
};

type PickerProps = {
  visible: boolean;
  items: PickerItem[];
  onSelect: (item: PickerItem) => void;
  onCancel: () => void;
  selectedValue?: string;
  title?: string;
  confirmButtonText?: string;
  cancelButtonText?: string;
};

const getStyles = (theme: ColorTheme) =>
  StyleSheet.create({
    overlay: {
      flex: 1,
      backgroundColor: theme.overlay,
      justifyContent: "flex-end",
    },
    modalContainer: {
      backgroundColor: theme.white,
      borderTopLeftRadius: 16,
      borderTopRightRadius: 16,
    },
    headerAction: { minHeight: 44, justifyContent: "center" },
    cancelButton: {
      color: theme.black80,
      fontSize: 16,
    },
    doneButton: headerActionStyle(theme),
    wheelContainer: {
      height: WHEEL_HEIGHT,
      position: "relative",
      //   backgroundColor: "blue",
    },
    wheel: {
      height: WHEEL_HEIGHT,
      //   backgroundColor: "red",
    },
    wheelItem: {
      height: ITEM_HEIGHT,
      justifyContent: "center",
      alignItems: "center",
      flexDirection: "row",
      gap: 8,
      // Keeps a long label (a full model id), shrunk to fit, off the edges.
      paddingHorizontal: 16,
    },
    wheelItemText: {
      fontSize: 18,
      color: theme.text01,
    },
    selectedItemText: {
      fontSize: 20,
      fontWeight: "600",
      color: theme.primary,
    },
    selectionIndicator: {
      position: "absolute",
      top: (WHEEL_HEIGHT - ITEM_HEIGHT) / 2,
      left: 0,
      right: 0,
      height: ITEM_HEIGHT,
      backgroundColor: theme.black10,
      borderRadius: 8,
      zIndex: -1,
    },
    fadeGradient: {
      position: "absolute",
      left: 0,
      right: 0,
      height: ITEM_HEIGHT * 2,
      zIndex: 1,
      opacity: 0.5,
      pointerEvents: "none",
    },
    fadeGradientTop: {
      top: 0,
      backgroundColor: theme.white,
    },
    fadeGradientBottom: {
      bottom: 0,
      backgroundColor: theme.white,
    },
    mask: {
      position: "absolute",
      top: 0,
      left: 0,
      right: 0,
      bottom: 0,
    },
  });

export const Picker: React.FC<PickerProps> = ({
  visible,
  items,
  onSelect,
  onCancel,
  selectedValue,
  title,
  confirmButtonText = "Done",
  cancelButtonText = "Cancel",
}) => {
  const theme = useTheme().colorTheme;
  const styles = getStyles(theme);
  const { height: screenHeight, width: screenWidth } = useWindowDimensions();
  const insets = useSafeAreaInsets();

  const translateY = useRef(new Animated.Value(screenHeight)).current;
  const wheel = useRef<ScrollView>(null);
  /** The row in the middle, while the wheel turns too. */
  const [middle, setMiddle] = useState(0);
  /** The row a tap turns the wheel to, until a finger turns it on. */
  const tapped = useRef<number | null>(null);
  const overlayOpacity = useRef(new Animated.Value(0)).current;

  const selectedIndex = useMemo(() => {
    if (!selectedValue) return 0;
    const index = items.findIndex((item) => item.value === selectedValue);
    return index >= 0 ? index : 0;
  }, [items, selectedValue]);

  const initialScrollY = selectedIndex * ITEM_HEIGHT;

  const showModal = useCallback(() => {
    translateY.stopAnimation();
    overlayOpacity.stopAnimation();
    translateY.setValue(screenHeight);
    overlayOpacity.setValue(0);
    Animated.parallel([
      Animated.timing(overlayOpacity, {
        toValue: 1,
        duration: 300,
        useNativeDriver: true,
      }),
      Animated.timing(translateY, {
        toValue: 0,
        duration: 300,
        useNativeDriver: true,
      }),
    ]).start();
  }, [overlayOpacity, screenHeight, translateY]);

  const hideModal = useCallback(() => {
    Animated.parallel([
      Animated.timing(overlayOpacity, {
        toValue: 0,
        duration: 300,
        useNativeDriver: true,
      }),
      Animated.timing(translateY, {
        toValue: screenHeight,
        duration: 300,
        useNativeDriver: true,
      }),
    ]).start(({ finished }) => {
      if (finished) onCancel();
    });
  }, [onCancel, overlayOpacity, screenHeight, translateY]);

  useEffect(() => {
    if (visible) {
      setMiddle(selectedIndex);
      tapped.current = null;
      showModal();
    }
  }, [selectedIndex, showModal, visible]);

  const handleDone = useCallback(() => {
    if (items.length === 0) return;
    const index = tapped.current ?? middle;
    onSelect(items[Math.min(index, items.length - 1)]);
    hideModal();
  }, [items, middle, onSelect, hideModal]);

  const handleCancel = useCallback(() => {
    hideModal();
  }, [hideModal]);

  const renderItem = useCallback(
    (item: PickerItem, index: number) => {
      const isSelected = index === middle;
      return (
        <Pressable
          key={item.value}
          testID={`picker-item-${item.value || "empty"}`}
          style={styles.wheelItem}
          accessibilityRole="radio"
          accessibilityLabel={item.label}
          accessibilityState={{ selected: isSelected }}
          onPress={() => {
            tapped.current = index;
            wheel.current?.scrollTo({ y: index * ITEM_HEIGHT });
          }}
          onAccessibilityTap={() => {
            onSelect(item);
            hideModal();
          }}
        >
          {item.icon}
          <Text
            numberOfLines={1}
            adjustsFontSizeToFit
            minimumFontScale={0.7}
            style={[
              styles.wheelItemText,
              isSelected && styles.selectedItemText,
            ]}
          >
            {item.label}
          </Text>
        </Pressable>
      );
    },
    [
      hideModal,
      middle,
      onSelect,
      styles.wheelItemText,
      styles.selectedItemText,
      styles.wheelItem,
    ],
  );

  if (!visible) return null;

  return (
    <Modal
      visible={visible}
      transparent
      animationType="none"
      onRequestClose={handleCancel}
    >
      <Animated.View
        style={[styles.overlay, { opacity: overlayOpacity }]}
        accessibilityViewIsModal
      >
        <Pressable
          style={styles.mask}
          onPress={handleCancel}
          accessibilityRole="button"
          accessibilityLabel={cancelButtonText}
        />
        <Animated.View
          style={[
            styles.modalContainer,
            {
              paddingBottom: insets.bottom,
              paddingLeft: insets.left,
              paddingRight: insets.right,
              transform: [{ translateY }],
            },
          ]}
        >
          <ScreenToolbar
            title={title}
            textActions
            inSheet
            left={
              <TouchableOpacity
                testID="picker-cancel"
                style={styles.headerAction}
                onPress={handleCancel}
                accessibilityRole="button"
                accessibilityLabel={cancelButtonText}
              >
                <Label
                  inset={screenWidth - TEXT_SIDE}
                  style={styles.cancelButton}
                >
                  {cancelButtonText}
                </Label>
              </TouchableOpacity>
            }
            right={
              <TouchableOpacity
                testID="picker-confirm"
                style={styles.headerAction}
                onPress={handleDone}
                disabled={items.length === 0}
                accessibilityRole="button"
                accessibilityLabel={confirmButtonText}
                accessibilityState={{ disabled: items.length === 0 }}
              >
                <Label
                  inset={screenWidth - TEXT_SIDE}
                  style={styles.doneButton}
                >
                  {confirmButtonText}
                </Label>
              </TouchableOpacity>
            }
          />

          <View style={styles.wheelContainer}>
            <View style={styles.selectionIndicator} />

            <ScrollView
              ref={wheel}
              style={styles.wheel}
              // The first tap would only close the keyboard under the picker.
              keyboardShouldPersistTaps="handled"
              showsVerticalScrollIndicator={false}
              snapToInterval={ITEM_HEIGHT}
              decelerationRate="fast"
              onScrollBeginDrag={() => {
                tapped.current = null;
              }}
              onScroll={(event) => {
                const { y } = event.nativeEvent.contentOffset;
                const index = Math.round(y / ITEM_HEIGHT);
                setMiddle(Math.max(0, Math.min(index, items.length - 1)));
              }}
              scrollEventThrottle={16}
              contentOffset={{ x: 0, y: initialScrollY }}
            >
              {/* Add padding items to center the first and last items */}
              <View style={{ height: (WHEEL_HEIGHT - ITEM_HEIGHT) / 2 }} />
              {items.map(renderItem)}
              <View style={{ height: (WHEEL_HEIGHT - ITEM_HEIGHT) / 2 }} />
            </ScrollView>

            {/* Fade gradients for better UX */}
            <View style={[styles.fadeGradient, styles.fadeGradientTop]} />
            <View style={[styles.fadeGradient, styles.fadeGradientBottom]} />
          </View>
        </Animated.View>
      </Animated.View>
    </Modal>
  );
};
