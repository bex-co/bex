# m9 global side drawer device qualification

Run this release gate against a disposable, non-production workspace on one physical iOS device and one physical Android device. Source-level completion (unit tests, typecheck, lint, Expo export, both platform bundles) does not claim this checklist has been executed on hardware with production tenant credentials.

## Setup

- Sign in on both platforms as an identity whose Render `GET /v1/users` returns a real name and email.
- Belong to at least two workspaces with distinct plans/roles so the switcher shows more than one row and truthful status.
- Keep the dashboard workspace list open as independent server evidence for names/plans/roles, and the OAuth session view for logout revocation.

## Open, reach, and dismiss

- From Status, Activity, Sessions, and Alerts, open the drawer with the header menu button, and again with a swipe from the left edge. Confirm the same single drawer instance appears everywhere and tabs/deep links keep their route and scroll state.
- Scroll each of the four down, as far as it goes, and press the menu button with a finger that moves a little before it lifts: the drawer opens. On Sessions, press **+ New** the same way: the form opens. Repeat with the device turned. The header stays in its place, also when the device turns or its text size changes while the page is scrolled, nothing shows through it, and a pull at the top shows the spinner below it.
- With the on-screen keyboard open in the search field of Status, press the menu button, and another time swipe from the left edge: the keyboard closes with both, and the account row is in view. Open the menu three times in a row and tap the account row each time: Settings opens every time. On a turned phone and a turned tablet, tap the search field on Status and on Activity: it moves above the keyboard and stays in view while you type. Dragging the page closes the keyboard.
- With the on-screen keyboard, upright, on Android with gesture navigation and with three buttons, and on an iPhone, in a workspace with GitHub connected:
  - Press **+ New** on Sessions five times in a row, closing the form with **X** in between: the keyboard opens with the form every time, and the recent repositories, Repository, Agent, Model and Sandbox stand above it. Write a task of 30 lines: its last line stays in view. Send nothing.
  - Press **Repository**, also while the keyboard is open: the keyboard opens with the list. Type until one repository is left: the search field and that row stand above the keyboard. Close the keyboard: the row stands above the system's bar.
  - Open a service's **Live logs** and press the search field: the newest line stands above the keyboard, and new lines still come into view. Close the keyboard with its own key: the newest line is at the foot of the page. Open it again and drag the list a little: it closes, and the log pauses only when the list was dragged to older lines.
- On Android and on an iPhone, open **Live logs** of a service that gets a request every few seconds. Go from **App** to **Request** to **All** five times, and stay on each for ten seconds: the newest line is at the foot within seconds, and new ones keep coming. Leave the app for 15 seconds and return, three times, once with each filter: the same. With more than 500 lines of different length, the page stands still between two lines. Then scroll up slowly, a few screens: no line moves except with the finger, also when the next line arrives, and after turning the device and turning it back the same lines are in view.
- Start the app upright, press **+ New** on Sessions, turn the device with the form open and close the form with **X**. Open the menu, close it with a swipe to the left, and press **+ New** again: **X** closes the form. Do it on a phone and on a tablet, turned to either side.
- On the same four screens, swipe right from the middle: the drawer stays closed. Swipe left and right across a row on Status: nothing opens. A tap on the row still opens it, and the page still scrolls from it.
- Swipe from the left edge of a service, database, key-value, session and log page. On the iPhone it goes back and the drawer stays closed. On Android with three-button navigation it opens the drawer. On Android with gesture navigation the system goes back, on tab screens too. Wherever it goes back, confirm that going back leads to a tab screen whose menu button opens the drawer.
- Close via: tapping the visible content sliver (backdrop), a leftward swipe, the header button target again after reopening, and Android hardware back. Confirm back closes the drawer before it would navigate away, and no invisible catcher keeps eating taps after an interrupted close.
- Swipe left from another workspace's row, from the account row, from the empty part of the menu and from the content sliver: each closes the drawer, the workspace stays, and Settings does not open. Give the swipe up on a row (a short slow one, one moved back, one to the right): the drawer stays open and nothing is selected. A tap on a row still selects, and a list longer than the screen still scrolls from a row.
- In Settings, swipe left and right on a row, on **Log out** and on an empty part, and from the left edge: nothing is selected, Settings stays open, and so does the drawer behind it. A tap on each still works, and Settings scrolls from a row and from a label. In a confirmation and in the session composer, swipe right from the left edge and close it: the drawer has not opened behind it. Swipe across a button of the confirmation, a repository in the list and the dimmed part above the agent wheel: nothing is pressed or closed. The row of recent repositories scrolls both ways, the agent wheel turns when it is dragged by a name and when a name is tapped, also as the first tap after typing a task, and at the largest text size a confirmation scrolls when it is dragged by its text.
- With the drawer open, and again with Settings, an unsent confirmation and an empty session composer, open a link (`bex:///services/<id>`) and tap an alert: the page is in front and the rest is closed, also when that page was already behind it. A composer with a typed task stays, and so does a confirmation that is sending.
- Restart a service and open a link to another service while it is sending: the other page opens on top, "Sending…" stays in front until the server answers, and the result is on the first page after going back. Then open links to the two services in turn, several times: going back shows each of them once, then the tab screen.
- With a service page open, open a link to a service that does not exist and tap **Back to Status**: a swipe from the left edge opens the drawer and does not go back to the service.
- Rapidly repeat open/close and interrupt the animation mid-slide; confirm it always settles fully open or fully closed with the backdrop state matching.

## Workspace switching

- Confirm every accessible workspace appears once, in API order, with name and localized role · plan, and exactly one checkmark on the current workspace.
- Tap the already-selected workspace: the drawer closes with no reload.
- Switch to another workspace: confirm the previous workspace's resource/usage data never flashes — the switching state shows, the boundary resets, then the new workspace renders — and the drawer closes only after the switch settles. Verify the selection persists across app relaunch for the same login session.
- Pull-to-refresh the list; force an offline state and confirm the offline note plus a reachable retry, with no other workspace's cached tenant data shown.

## Personal status, settings, and logout

- Confirm the footer shows the signed-in name with email beneath (or email-only / an honest "Signed in" when the server returns a partial identity), pinned below the scrolling workspace list (on a turned phone at large text sizes it is the end of the list), with a chevron indicating it opens Settings. At the largest text size the name, the email and the offline message are whole there, on as many lines as they need, the initials fit their circle, and Settings shows the same name and email larger.
- Force the current-user read offline/unavailable and confirm the footer shows the distinct offline/unavailable status with an explicit retry (a separate row, not nested in the Settings target), while workspace supervision stays usable.
- Tap the identity row: confirm the full-screen Settings sheet opens with the signed-in identity, a Color scheme selector (System/Light/Dark), a Language selector (English/中文), Log out, and the app version. Close it and confirm the drawer is still open behind.
- Change the color scheme and language: confirm both apply immediately and survive an app relaunch (persisted on device only; never in the auth store). Color scheme "System" tracks the OS setting.
- Tap Log out in Settings: confirm a native confirmation appears. Cancel it — nothing happens. Confirm it — exactly one sign-out runs, the sheet closes, and the auth guard returns to sign-in. Double-tap Log out and the confirmation control; confirm at most one sign-out sequence and no second dialog.
- Log out while offline: confirm local credentials and identity-bound state are cleared even though remote revocation cannot complete (no false failure surfaced).

## Accessibility, safe areas, and responsiveness

- With a screen reader on, open the drawer: confirm one named menu surface, the selected workspace announced as selected, focus moved into the menu, obscured app content not traversable, and focus returning logically on close.
- With the drawer open, turn the phone both ways and upright again: every workspace's name and role is whole beside the notch, and the content sliver starts at the menu's edge. Close the drawer while the phone is turned: the page has its margin beside the notch. Do the same with Settings open over the drawer: it stays open. Repeat at the largest text size: the whole menu scrolls, the logo and the account row included.
- On Android, with three-button navigation and with gestures, in light and in dark, turn the phone to each side: the tab bar is as wide as the cards, clear of the notch and of the buttons, each of its tabs opens, and the strip under the buttons has the page's color. Do it with the app's own **Dark** on a light phone and its **Light** on a dark one too: nothing white or black shows, and the buttons can be seen. Upright with three buttons the list fades out under them. Open a confirmation: the buttons can be seen there too.
- Verify safe-area insets (notch/home indicator), rotation (width recomputes and stays capped), large Dynamic Type / font scaling (no clipped or untappable rows), light and dark themes, and reduced-motion (open/close is instant, no slide).

## Gesture ownership and negative scope

- On a log page at the largest text size, swipe the filters left and then right: confirm they scroll both ways and the drawer does not open. Confirm vertical scrolls and tab presses are never captured as a drawer drag, and the drawer remains fully usable by button alone.
- Verify the drawer adds no route or control for service creation, desktop/service configuration, billing, deletion, or any other destructive surface. The only surfaces are workspace switching, the identity read, and the personal Settings sheet (device-local color scheme, language, and logout) — Settings is a Modal, not a new `app/` route. Confirm the old Status-page workspace picker and logout icon are gone.
- Verify dashboard workspace names/plans/roles and the account name/email match what the phone shows for the same caller.
