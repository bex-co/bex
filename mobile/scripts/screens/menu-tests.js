// The menu and Settings: their rows, a swipe, and a turned phone.
const {
  world,
  ADA,
  TURNED,
  UPRIGHT,
  adapters,
  drawn,
  h,
  headings,
  inputs,
  label,
  modals,
  openDrawerLayout,
  plainTabs,
  press,
  statusAnswer,
  stops,
  styleOf,
  swipe,
  swipeFrom,
  translate,
  treeText,
  turn,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { dataBoundary } = require("../../src/common/apollo/data-boundary");
const { TextInput } = require("../../src/components/text-input");
const {
  ResourceStatusScreen,
} = require("../../src/features/resources/resource-status-screen");

test("the drawer stays open while a workspace is switched, and while its screens come up", async () => {
  const app = await openDrawerLayout();
  // The navigator forgets the screens it lost in a timer of its own.
  const settle = () =>
    React.act(() => new Promise((resolve) => setTimeout(resolve, 5)));
  let release;
  const stop = dataBoundary.registerResetHandler(
    () => new Promise((resolve) => (release = resolve)),
  );
  try {
    await app.link("/services/srv-a");
    await app.answer();
    await app.openDrawer();
    await app.pressRow("tea-b, ");
    await settle();
    assert.ok(!app.text().includes("Page of srv-a"));
    assert.ok(app.drawer());
    await React.act(async () => release());
    assert.equal(app.drawer(), false);

    await app.openDrawer();
    await app.answer();
    await settle();
    assert.match(app.text(), /Tabs/);
    assert.ok(app.drawer());
  } finally {
    stop();
    await app.close();
  }
});
const LEFT = [
  [-20, 2],
  [-60, 4],
  [-150, 6],
];
const RIGHT = LEFT.map(([x, y]) => [-x, y]);
test("at the largest text size the menu shows a workspace's name in two lines, and its whole role and plan", async (t) => {
  t.after(() => (world.fontScale = 1));
  const { workspaces } = workspaceData(["tea-a", "tea-b"]);
  const named = () => ({
    workspaces: [
      { ...workspaces[0], name: "acme-production" },
      { ...workspaces[1], name: "acme-staging" },
    ],
  });
  // Of 390 points the menu has 331.5, a row 299.5, and a name beside the check 265.5.
  for (const [language, role] of [
    ["en", "Admin · Free"],
    ["ru", "Администратор · Free"],
  ]) {
    for (const scale of [1, 3.571]) {
      world.fontScale = scale;
      const app = await openDrawerLayout({ MobileWorkspaces: named });
      try {
        world.locale = language;
        await app.openDrawer();
        for (const { name } of named().workspaces) {
          const row = app.root.container.queryAll(
            (node) =>
              node.type === "Pressable" &&
              node.props.accessibilityLabel?.startsWith(name),
          )[0];
          const title = drawn(row, name);
          const status = drawn(row, role);
          if (scale === 1) {
            assert.deepEqual([title.lines, title.size], [1, 16]);
            assert.deepEqual([status.lines, status.size], [1, 13]);
            continue;
          }
          assert.deepEqual([title.lines, title.ellipsis], [2, "middle"]);
          assert.equal(status.lines, undefined);
          for (const { longest } of [title, status])
            assert.ok(longest <= 265.5, `${name}: ${longest}`);
        }
      } finally {
        await app.close();
      }
    }
  }
});
test("at the largest text size the menu and Settings show the whole name and email, and initials that fit their circle", async (t) => {
  t.after(() => {
    world.account = ADA;
    world.fontScale = 1;
    world.phone = UPRIGHT;
  });
  const name = "Wilhelmina Worthington-Featherstonehaugh";
  const email = "wilhelmina.worthington-featherstonehaugh@example.com";
  world.account = { status: "ready", user: { name, email } };
  // Sizes of the name, the email and the initials, and how far the email grows.
  const menu = { at: [16, 13, 14], grows: 2 };
  const settings = { at: [18, 13, 18], grows: 3.571 };
  const check = (place, room, { at, grows }, about) => {
    const shown = [name, email, "WW"].map((text) => drawn(place, text));
    const [first, second, initials] = shown;
    const lines = world.fontScale === 1 ? 1 : undefined;
    assert.deepEqual([first.lines, second.lines], [lines, lines], about);
    if (world.fontScale === 1) {
      const sizes = shown.map(({ size }) => size);
      assert.deepEqual(sizes, at, about);
      return;
    }
    // The name keeps its words whole. The email may break anywhere.
    assert.ok(first.longest <= room, `${about}: ${first.longest}`);
    assert.ok(Math.abs(second.size - at[1] * grows) < 0.01, about);
    // A W is 0.92 of the font size wide and 0.7 high.
    const [circle] = place.queryAll((node) =>
      node.children.some(
        (child) => child.type === "Text" && child.children.join("") === "WW",
      ),
    );
    const across = Math.hypot(2 * 0.92, 0.7) * initials.size;
    assert.ok(across <= styleOf(circle).width, `${about}: ${across}`);
  };
  for (const scale of [1, 3.571]) {
    world.fontScale = scale;
    const app = await openDrawerLayout();
    try {
      await app.openDrawer();
      // Beside the picture and the arrow the menu's 299.5 points leave 215.5.
      check(app.row("Signed in as W"), 215.5, menu, `menu ${scale}`);
      // A screen reader hears the name, and not the letters that stand for it.
      assert.deepEqual(stops(app.row("Signed in as W")), [
        `Signed in as ${name} ${email}`,
      ]);
      await app.pressRow("Signed in as W");
      const [modal] = app.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      check(modal, 294, settings, `Settings ${scale}`);
      assert.deepEqual(stops(modal).slice(1, 5), [
        translate("settings.title"),
        name,
        email,
        translate("settings.colorScheme"),
      ]);
      assert.deepEqual(headings(app.root.container).slice(-4), [
        translate("drawer.workspaces"),
        translate("settings.title"),
        translate("settings.colorScheme"),
        translate("settings.language"),
      ]);
    } finally {
      await app.close();
    }
  }
});
test("at the largest text size the menu says in whole words that the account could not be loaded", async (t) => {
  t.after(() => {
    world.account = ADA;
    world.fontScale = 1;
  });
  world.fontScale = 3.571;
  for (const [language, status, key] of [
    ["en", "offline", "drawer.identityOffline"],
    ["de", "unavailable", "drawer.identityUnavailable"],
    ["ru", "offline", "drawer.identityOffline"],
  ]) {
    world.account = { status, retry: () => undefined };
    const app = await openDrawerLayout();
    try {
      world.locale = language;
      await app.openDrawer();
      const [menu] = app.root.container.queryAll(
        (node) => node.props.accessibilityViewIsModal,
      );
      for (const text of ["drawer.signedIn", key, "drawer.identityRetry"]) {
        const { lines, longest } = drawn(menu, translate(text));
        assert.equal(lines, undefined, translate(text));
        assert.ok(longest <= 215.5, `${translate(text)}: ${longest}`);
      }
    } finally {
      await app.close();
    }
  }
});
test("the menu closes the keyboard and lets nobody type into the page, opened with its button or pulled out from the edge", async () => {
  world.tabs = () => h(TextInput);
  const closeMenu = (app) => app.pressRow(translate("drawer.closeBackdrop"));
  for (const open of [
    (app) => app.openDrawer(),
    // Given up again: the keyboard closes when the swipe takes hold.
    (app) => swipeFrom(4, inputs(app)[0], [20, 0], [0, 0]),
  ]) {
    const app = await openDrawerLayout();
    const editable = () => inputs(app)[0].props.editable !== false;
    try {
      await app.answer();
      inputs(app)[0].props.onFocus();
      assert.ok(world.focusedField);
      await open(app);
      assert.equal(world.focusedField, null);
      assert.ok(!editable());
      // Not before the page is back in its place.
      await app.openDrawer();
      await closeMenu(app);
      assert.ok(!editable());

      adapters["react-native"].Animated.timing = () => ({
        start: (done) => done?.(),
      });
      await app.openDrawer();
      await closeMenu(app);
      assert.ok(editable());
      assert.equal(world.focusedField, null, "only a tap opens it again");
    } finally {
      await app.close();
    }
  }
});
test("what holds a dialog that is not open takes no touch from the row under it", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    const [menu] = app.root.container.queryAll(
      (node) => node.props.accessibilityViewIsModal,
    );
    const outside = menu.children.filter(
      ({ type, children }) => type === "View" && !children.length,
    );
    assert.deepEqual(
      outside.map(({ props }) => props.pointerEvents),
      ["box-none"],
    );
  } finally {
    await app.close();
  }
});
test("a swipe left that starts on the menu closes it, and presses nothing", async () => {
  const app = await openDrawerLayout();
  const shown = () =>
    app.row("tea-a, ")?.props.accessibilityState.selected &&
    !app.row("tea-b, ").props.accessibilityState.selected;
  try {
    for (const start of [
      () => app.row("tea-b, "),
      () => app.row("Signed in as Ada"),
      // The empty part under the list.
      () => app.row(translate("drawer.menuLabel")),
    ]) {
      await app.openDrawer();
      assert.ok(shown());
      await swipe(start(), ...LEFT);
      assert.equal(app.drawer(), false);
      assert.equal(app.settings(), false);
      assert.ok(shown());
    }
    // The strip of page beside the menu.
    await app.openDrawer();
    await swipe(app.row(translate("drawer.closeBackdrop")), ...LEFT);
    assert.equal(app.drawer(), false);
  } finally {
    await app.close();
  }
});
test("a swipe on the menu that is given up leaves it open, and presses nothing", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    for (const places of [
      [[-20, 0]],
      [
        [-60, 0],
        [-20, 0],
        [0, 0],
      ],
      [
        [40, 0],
        [80, 0],
      ],
    ])
      for (const name of ["tea-b, ", "Signed in as Ada"]) {
        await swipe(app.row(name), ...places);
        assert.ok(app.drawer(), `${name}${places}`);
        assert.equal(app.settings(), false, `${name}${places}`);
        assert.ok(app.row("tea-a, ").props.accessibilityState.selected);
      }

    // A finger that trembles still taps.
    await swipe(app.row("tea-a, "), [-3, 2]);
    assert.equal(app.drawer(), false);
    await app.openDrawer();
    await swipe(app.row("tea-b, "), [-3, 2]);
    await app.answer();
    assert.equal(app.drawer(), false);
    await app.openDrawer();
    assert.ok(app.row("tea-b, ").props.accessibilityState.selected);
  } finally {
    await app.close();
  }
});
test("a swipe to the right on a page opens the menu from the left edge, and not from the middle", async () => {
  const app = await openDrawerLayout();
  const drawn = (text) =>
    app.root.container.queryAll(
      (node) => node.type === "Text" && treeText({ container: node }) === text,
    )[0];
  try {
    for (const [path, text] of [
      ["/", "Tabs"],
      ["/services/srv-a", "Page of srv-a"],
    ]) {
      await app.link(path);
      await app.answer();
      for (const [startX, opens] of [
        [4, true],
        [32, true],
        [33, false],
        [195, false],
        [320, false],
      ]) {
        await swipeFrom(startX, drawn(text), ...RIGHT);
        assert.equal(app.drawer(), opens, `${path} from ${startX}`);
        if (opens) await app.pressRow(translate("drawer.closeBackdrop"));
        assert.equal(app.drawer(), false);
      }
    }
  } finally {
    await app.close();
  }
});
test("a swipe across a row of the page presses nothing, and a tap that slipped still does", async () => {
  world.tabs = () => h(ResourceStatusScreen);
  const app = await openDrawerLayout({
    MobileResourceStatus: () => statusAnswer("api"),
  });
  const page = () => app.text().includes("Page of srv-a");
  try {
    await app.answer();
    for (const places of [LEFT, RIGHT]) {
      await swipeFrom(195, app.row("api, "), ...places);
      await app.answer();
      assert.ok(!page() && !app.drawer(), `${places}`);
    }
    await swipeFrom(195, app.row("api, "), [12, 2]);
    await app.answer();
    assert.ok(page());
  } finally {
    world.tabs = plainTabs;
    await app.close();
  }
});
test("a swipe in a modal stays in it: Settings stays open, and no menu opens behind a dialog", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openSettings();
    for (const start of [
      () => app.row(translate("settings.themeDark")),
      () =>
        app.root.container
          .queryAll((node) => node.type === "ScrollView")
          .find((node) => treeText({ container: node }).includes("Deutsch")),
    ]) {
      await swipe(start(), ...LEFT);
      assert.ok(app.settings() && app.drawer());
    }

    await app.link("/services/srv-a");
    await app.answer();
    await press(app, label("restartService"));
    assert.equal(app.drawer(), false);
    const [dialog] = app.root.container.queryAll(
      (node) => node.type === "SafeAreaProvider",
    );
    const message = dialog.queryAll((node) => node.type === "Text")[0];
    for (const start of [dialog.children[0], message]) {
      await swipe(start, ...RIGHT);
      assert.equal(app.drawer(), false);
      assert.equal(modals(app), 1);
    }
  } finally {
    await app.close();
  }
});
test("a swipe across a row in a modal presses nothing, and a tap that slipped still does", async (t) => {
  t.after(() => (world.chooseLanguage = () => undefined));
  const chosen = [];
  world.chooseLanguage = (language) => chosen.push(language);
  const app = await openDrawerLayout();
  const swipes = [
    [4, RIGHT],
    [195, LEFT],
    [195, RIGHT],
  ];
  try {
    await app.openSettings();
    for (const [startX, places] of swipes) {
      await swipeFrom(startX, app.row("Español"), ...places);
      assert.deepEqual(chosen, [], `${startX} ${places}`);
      assert.ok(app.settings() && app.drawer());
    }
    // The edge is the drawer's only on a page.
    for (const startX of [4, 195])
      await swipeFrom(startX, app.row("Español"), [12, 2]);
    assert.deepEqual(chosen, ["es", "es"]);

    await app.link("/services/srv-a");
    await app.answer();
    await press(app, label("restartService"));
    const cancel = () => app.row(translate("common.cancel"));
    for (const [startX, places] of swipes) {
      await swipeFrom(startX, cancel(), ...places);
      assert.equal(modals(app), 1, `${startX} ${places}`);
    }
    await swipeFrom(195, cancel(), [12, 2]);
    assert.equal(modals(app), 0);
  } finally {
    await app.close();
  }
});
test("a touch on a text in a modal is left to the native modal, so that iOS scrolls the list around it", async () => {
  const app = await openDrawerLayout();
  try {
    await app.openSettings();
    const text = app.root.container
      .queryAll((node) => node.type === "Text")
      .find(
        (node) =>
          treeText({ container: node }) === translate("settings.language"),
      );
    // iOS scrolls no list in a view that has the touch.
    assert.equal((await swipe(text, [0, -60])).type, "Modal");
  } finally {
    await app.close();
  }
});
// --- A turned phone (w42-routine/028) ---
test("on a turned phone the menu's rows start beside the notch and keep their width", async (t) => {
  t.after(() => {
    world.fontScale = 1;
    world.phone = UPRIGHT;
  });
  for (const [scale, language, role] of [
    [1, "en", "Admin · Free"],
    [3.571, "ru", "Администратор · Free"],
  ]) {
    world.fontScale = scale;
    const app = await openDrawerLayout();
    try {
      world.locale = language;
      await app.openDrawer();
      await turn(TURNED);
      const menu = styleOf(app.row(translate("drawer.menuLabel")));
      assert.deepEqual([menu.paddingLeft, menu.width], [47, 340 + 47]);
      // Of the 340 points a name beside the check has 274.
      for (const text of ["tea-a", role]) {
        const { longest } = drawn(app.row("tea-a, "), text);
        assert.ok(longest <= 274, `${text}: ${longest}`);
      }
    } finally {
      await app.close();
      world.phone = UPRIGHT;
    }
  }
});
test("on a turned phone a long name in Settings keeps clear of the notch", async (t) => {
  const name = "Donaudampfschifffahrtsgesellschaft";
  t.after(() => {
    world.account = ADA;
    world.fontScale = 1;
    world.phone = UPRIGHT;
  });
  world.account = { status: "ready", user: { name, email: "" } };
  world.fontScale = 3.571;
  const app = await openDrawerLayout();
  try {
    await app.openDrawer();
    await app.pressRow("Signed in as D");
    await turn(TURNED);
    const [modal] = app.root.container.queryAll(
      (node) => node.type === "Modal",
    );
    // Of 844 points the notch takes 47, the picture and the margins 96.
    const { longest } = drawn(modal, name);
    assert.ok(longest <= 701, `${longest}`);
  } finally {
    await app.close();
  }
});
test("a phone turned with the menu open moves the page to the menu's new edge", async (t) => {
  t.after(() => (world.phone = UPRIGHT));
  const app = await openDrawerLayout();
  try {
    await turn(TURNED);
    await turn(UPRIGHT);
    assert.deepEqual(app.moved, []);
    await app.openDrawer();
    await turn(TURNED);
    assert.deepEqual(app.moved, [1]);
    await turn(UPRIGHT);
    assert.deepEqual(app.moved, [1, 1]);
  } finally {
    await app.close();
  }
});
test("the page's frame changes when the menu has closed, so that iOS measures the notch again", async () => {
  const app = await openDrawerLayout();
  // The app's own drawer is the only view that is moved.
  const frame = () => {
    const [page] = app.root.container.queryAll(
      (node) => styleOf(node).transform,
    );
    return Object.entries(styleOf(page)).filter(([name]) =>
      /^margin/.test(name),
    );
  };
  try {
    const closed = frame();
    await app.openDrawer();
    assert.notDeepEqual(frame(), closed);
    // Not before the page is back in its place.
    await app.pressRow(translate("drawer.closeBackdrop"));
    assert.notDeepEqual(frame(), closed);

    adapters["react-native"].Animated.timing = () => ({
      start: (done) => done?.(),
    });
    await app.openDrawer();
    await app.pressRow(translate("drawer.closeBackdrop"));
    assert.deepEqual(frame(), closed);
  } finally {
    await app.close();
  }
});
test("at large text sizes on a turned phone the whole menu scrolls, and Settings stays open while it turns", async (t) => {
  t.after(() => {
    world.fontScale = 1;
    world.phone = UPRIGHT;
  });
  const scrolling = (app) => {
    const [list] = app.root.container.queryAll(
      (node) => node.type === "FlatList",
    );
    return ["bex", "Ada"].map((text) =>
      treeText({ container: list }).includes(text),
    );
  };
  for (const [scale, whole] of [
    [1, false],
    [3.571, true],
  ]) {
    world.fontScale = scale;
    const app = await openDrawerLayout();
    try {
      await app.openDrawer();
      assert.deepEqual(scrolling(app), [false, false], `${scale}`);
      await turn(TURNED);
      assert.deepEqual(scrolling(app), [whole, whole], `${scale}`);
      await app.pressRow("Signed in as Ada");
      assert.ok(app.settings());
      await turn(UPRIGHT);
      assert.ok(app.settings(), `${scale}`);
      await turn(TURNED);
      assert.ok(app.settings(), `${scale}`);
    } finally {
      await app.close();
      world.phone = UPRIGHT;
    }
  }
});
