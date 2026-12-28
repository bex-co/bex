import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactElement,
} from "react";
import {
  FlatList,
  Keyboard,
  StyleSheet,
  View,
  type CellRendererProps,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
  type ScrollView,
  type StyleProp,
  type ViewStyle,
} from "react-native";
import { LineHeights } from "./line-heights";
import type { LogSession } from "./log-session";
import type { LogLine } from "./types";

type ScrollEvent = NativeSyntheticEvent<NativeScrollEvent>;

/** This close to the end, in points, is at the end, as on the dashboard. */
const NEAR_END = 24;

/** Two or three frames, in ms, for the native view to do what it was asked. */
const SCROLL_CHECK = 50;

/** How many rows one draw adds. */
const DRAWN_AT_ONCE = 30;
/** In ms: FlatList draws new lines, or the last ones measured are laid out. */
const MEASURE_NEXT = 30;
/** In ms, longer than between two updates: a log that races is not measured. */
const BURST_OVER = 300;

/**
 * One set of results, open at its newest line. It stays there while lines
 * arrive, until the reader scrolls up: that pauses the session, and scrolling
 * back to the end resumes it. Give each set of results its own `key`.
 */
export function LogList({
  session,
  lines,
  paused,
  renderLine,
  empty,
  style,
}: {
  session: LogSession;
  lines: readonly LogLine[];
  paused: boolean;
  renderLine: (line: LogLine) => ReactElement;
  empty: ReactElement | null;
  style?: StyleProp<ViewStyle>;
}) {
  const hasLines = lines.length > 0;
  /**
   * The gaps above and below the rows drawn are as high as the rows they stand
   * for, so that drawing those moves nothing the reader sees.
   */
  const [heights] = useState(() => new LineHeights());
  /** Of a burst, the list draws the newest lines. These are of the rest. */
  const [skipped, setSkipped] = useState<readonly LogLine[]>([]);
  // A row of another height than it had: all are measured again.
  const [Row] = useState(() => rowOf(heights, () => setSkipped([])));
  /** The first draw is of every line, for its height. FlatList would keep them. */
  const [drawn, setDrawn] = useState(false);
  const newest = useRef<string>(undefined);
  const list = useRef<FlatList<LogLine>>(null);
  /** Whether the reader is at the end, or wants to be. */
  const atEnd = useRef(true);
  /** The pause is a scroll's, not the button's. */
  const scrollPaused = useRef(false);
  /** Only a scroll by a finger, or by its momentum, is the reader's. */
  const hand = useRef<"off" | "down" | "momentum">("off");
  /**
   * The lowest place the reader was at. A scroll up is measured from here:
   * lines that arrive under the finger move the end away, not the reader.
   */
  const lowest = useRef(0);
  /** The heights React Native told, and where the native view says it is. */
  const place = useRef({ content: 0, list: 0, offset: 0 });
  const check = useRef<ReturnType<typeof setTimeout>>(undefined);

  // FlatList.scrollToEnd goes where the average row height puts the end, which
  // is wrong for lines that wrap. The native view knows its own end. The rows
  // drawn there make the content longer, which leads here again. Android tells
  // the new length first and scrolls before it puts the rows up, so the view
  // may stop at its old end: ask until it is at the new one.
  const showEnd = useCallback(() => {
    clearTimeout(check.current);
    if (!hasLines || !atEnd.current || hand.current === "down") return;
    const scroll = list.current?.getNativeScrollRef() as ScrollView | null;
    scroll?.scrollToEnd({ animated: false });
    check.current = setTimeout(() => {
      const { content, list: height, offset } = place.current;
      if (offset < content - height - 1) showEnd();
    }, SCROLL_CHECK);
  }, [hasLines]);

  useEffect(() => () => clearTimeout(check.current), []);

  // Not while paused: new heights would move what the reader looks at.
  useEffect(() => {
    if (paused || !drawn) return;
    const shown = lines.findLastIndex(({ id }) => id === newest.current);
    const burst = lines.length - 1 - shown > DRAWN_AT_ONCE;
    newest.current = lines.at(-1)?.id;
    const timer = setTimeout(
      () => setSkipped(heights.toMeasure(lines, DRAWN_AT_ONCE)),
      burst ? BURST_OVER : MEASURE_NEXT,
    );
    return () => clearTimeout(timer);
  }, [drawn, heights, lines, paused, skipped]);

  useEffect(() => {
    if (paused) return;
    atEnd.current = true;
    scrollPaused.current = false;
    showEnd();
  }, [paused, showEnd]);

  // iOS moves the list's edge along with the keyboard, after `onLayout` told
  // where it will be. Until it is there, the native view's end is the old one.
  useEffect(() => {
    const listeners = (["keyboardDidShow", "keyboardDidHide"] as const).map(
      (moved) => Keyboard.addListener(moved, showEnd),
    );
    return () => listeners.forEach((listener) => listener.remove());
  }, [showEnd]);

  // A scroll's pause ends with the lines it was made for.
  useEffect(
    () => () => {
      if (scrollPaused.current) session.setPaused(false);
    },
    [session],
  );

  const reach = (end: boolean) => {
    if (end === atEnd.current) return;
    atEnd.current = end;
    scrollPaused.current = !end && !paused;
    session.setPaused(!end);
  };

  const onScroll = ({ nativeEvent }: ScrollEvent) => {
    const end = endOf(nativeEvent);
    // Without the bounce past either edge.
    const offset = Math.max(0, Math.min(nativeEvent.contentOffset.y, end));
    place.current.offset = offset;
    if (hand.current === "off" || offset > lowest.current)
      lowest.current = offset;
    if (hand.current === "off") return;
    if (offset >= end - NEAR_END) reach(true);
    else if (offset < lowest.current - NEAR_END) reach(false);
  };

  /** The hand let go: catch up with what arrived under it. */
  const letGo = ({ nativeEvent }: ScrollEvent) => {
    hand.current = "off";
    if (nativeEvent.contentOffset.y < endOf(nativeEvent)) showEnd();
  };

  return (
    <FlatList
      ref={list}
      data={lines}
      keyExtractor={(item) => item.id}
      renderItem={({ item }) => renderLine(item)}
      CellRendererComponent={Row}
      getItemLayout={heights.layout}
      ListHeaderComponent={
        skipped.length > 0 ? (
          <View aria-hidden style={styles.measured}>
            {skipped.map((line) => (
              <View
                key={line.id}
                onLayout={({ nativeEvent }) =>
                  heights.measured(line.id, nativeEvent.layout.height)
                }
              >
                {renderLine(line)}
              </View>
            ))}
          </View>
        ) : null
      }
      ListHeaderComponentStyle={styles.outOfSight}
      style={style}
      initialNumToRender={drawn ? 0 : lines.length}
      maxToRenderPerBatch={DRAWN_AT_ONCE}
      windowSize={9}
      removeClippedSubviews
      keyboardDismissMode="on-drag"
      onLayout={({ nativeEvent }) => {
        place.current.list = nativeEvent.layout.height;
        // A drag closes the keyboard, and the list grows under the finger.
        lowest.current = 0;
        showEnd();
      }}
      onContentSizeChange={(_, height) => {
        place.current.content = height;
        if (hasLines) setDrawn(true);
        showEnd();
      }}
      onScroll={onScroll}
      onScrollBeginDrag={() => {
        hand.current = "down";
      }}
      onScrollEndDrag={(event) => {
        // A flick goes on as momentum.
        if (event.nativeEvent.velocity?.y) hand.current = "off";
        else letGo(event);
      }}
      onMomentumScrollBegin={() => {
        hand.current = "momentum";
      }}
      onMomentumScrollEnd={(event) => {
        // Not when a finger has caught the moving list.
        if (hand.current === "momentum") letGo(event);
      }}
      ListEmptyComponent={empty}
    />
  );
}

/** The list's row, which tells its height. */
function rowOf(heights: LineHeights, onResize: () => void) {
  return function Row({ item, ...row }: CellRendererProps<LogLine>) {
    return (
      <View
        {...row}
        onLayout={({ nativeEvent }) => {
          if (heights.drawn(item.id, nativeEvent.layout.height)) onResize();
        }}
      />
    );
  };
}

function endOf({ contentSize, layoutMeasurement }: NativeScrollEvent): number {
  return Math.max(0, contentSize.height - layoutMeasurement.height);
}

const styles = StyleSheet.create({
  outOfSight: { height: 0, overflow: "hidden" },
  // Out of the flow, or its rows would be no taller than what they lie in.
  measured: { position: "absolute", left: 0, right: 0 },
});
