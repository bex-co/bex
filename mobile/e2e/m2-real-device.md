# m2 physical-device release qualification

Run this checklist before distributing bex mobile through TestFlight, a Play testing track, or a production app store. Source merge and CI exports do not count as physical-device evidence.

## Preconditions

- One supported physical iPhone/iPad and one supported physical Android device.
- A phone-reachable HTTPS Hydra/dashboard/bex-api environment.
- `scripts/ops/auth-bootstrap-client.sh` has provisioned the public `bex-mobile` client with the exact `co.bex.mobile:/oauth2redirect` private-use redirect (accepted-risk custom scheme; see ADR012).
- A test identity with MFA and membership in two workspaces containing visibly different fixtures.
- A development or release build using the official `co.bex.mobile` bundle/package id; Expo Go is not valid because it does not own the production redirect.

## Evidence matrix

Record device model, OS version, build commit, environment, timestamp, and pass/fail for every row on both platforms. Screenshots must not contain tokens, authorization codes, recovery codes, or other credentials.

1. **System-browser sign-in:** launch signed out, confirm the OS browser—not a WebView—opens Hydra/Kratos, complete password + MFA, and return through the exact native callback.
2. **Cold restore:** terminate the app, relaunch it, and confirm protected UI stays behind the loading gate while refresh rotates; no prior-workspace content flashes.
3. **Workspace isolation:** switch between the two workspaces while a request is in flight and confirm the old workspace disappears during switching and never reappears in late responses.
4. **Offline expiry:** expire/revoke the access token, take the device offline, relaunch, and confirm the app exposes no protected/cached tenant content; reconnect and retry successfully.
5. **Logout:** log out on a slow network, and again more than 15 minutes after the last refresh (on the workspace error screen, which refreshes nothing). Each time, confirm protected UI disappears immediately, then verify the old access token returns 401 and the old refresh chain returns `invalid_grant`. Then log out offline: protected UI disappears immediately, and the sign-in screen says that the server does not know yet and names Settings → Connected agents. Reconnect with the app still open: the notice goes away and the old refresh chain returns `invalid_grant`. Log out offline once more, close the app before reconnecting, and relaunch it online: it asks for a sign-in, the old refresh chain still works (the app keeps no token to revoke it with), and revoking bex mobile under Settings → Connected agents ends it.
6. **Invalid callback:** open a malformed `co.bex.mobile:/oauth2redirect/...` and an unclaimed `bex://` callback; confirm neither authenticates and no resource screen opens.
7. **iOS reinstall:** while signed in, delete the app, install it again on the same phone and open it. Protected UI stays behind the loading gate until a refresh succeeds, and then the same session is open. Staying signed in is the expected result, not a failure ([ADR012 §8b](../../docs/ADR012-auth.md#8b-first-party-native-mobile-client-w11m2), "Deleting the app is not a Log out").
8. **Android backup/restore:** restore/reinstall with platform backup enabled and confirm SecureStore credentials are absent/unusable and sign-in is required.
9. **Accessibility and layout:** exercise sign-in, workspace picker, errors, and deep links with VoiceOver/TalkBack, large text, light/dark mode, rotation, and tablet/large-screen layout.

10. **One callback, one exchange:** sign in on both platforms with the browser flow, then with the app terminated while the browser is open, so that only the deep link returns to it. Each time the app must sign in, Hydra must log exactly one `/oauth2/token` authorization-code exchange, and a refresh 15 minutes later must still work (a code redeemed twice may revoke the tokens). On Android end the app with `adb shell am kill co.bex.mobile` while the browser is in front; afterwards the first Back must leave the app.
11. **Callback at another address:** while a sign-in is open in the browser, open `bex://oauth2redirect?code=x&state=y`. The app must say that sign-in did not complete, send no token request, and still finish the sign-in that was open.
12. **Android, a sign-in left halfway:** sign up with a new email address as far as the page that asks for the code. Read the code in the phone's mail app and open bex by its icon: the page must be as you left it, take the code, and end signed in. Do it once more with another address and end the browser too, on the home screen, with `adb shell am kill com.android.chrome`: the page loads again and must still ask for the code. Enter it, and end the browser the same way on the page that asks for a password: it must still ask for one, and then end signed in in the app. Log out and sign in as far as **Authorize access**. Go to the home screen, end the app with `adb shell am kill co.bex.mobile`, and open it by its icon: the page must still be there. Close it with Back: the sign-in screen must be there, and **Continue securely** must open a new page; approving it signs in. Then log out, open any `bex://` link and sign in: the first Back must leave the app, and its icon must open it at once, with nothing loading.
13. **Android, a page made small:** sign up with a new email address as far as the page that asks for the code, and tap Chrome's **Minimize** (the arrow beside the X). The sign-in screen must be there, with the page as a small window over it. Wait until ten minutes have passed since **Continue securely**, open the small window, enter the code, choose a password and approve: the app must end signed in. Log out, sign in as far as **Authorize access**, minimize the page, tap **Continue securely** again and approve on the new page: signed in too.
14. **The phone's time zone and clock:** with a service's page open, go to the phone's settings, choose another time zone and switch the 24-hour clock, and come back without ending the app. The times of the deploys, and those on **Status**, **Alerts** and in the logs, must be in the new zone at once. All but the log's follow the 24-hour switch. A log line always has 24 hours.

## Release decision

A failure blocks distribution. File the failure as a w11 inbox note or milestone task with device/OS/build details and sanitized reproduction evidence; do not weaken the checklist or substitute simulator/export evidence.
