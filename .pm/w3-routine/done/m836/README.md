# w3-routine · m836 — A create form's button can be pressed at any time, and marks what is missing, as on Render

**Worker:** worker3 **Goal:** one press on an incomplete create form creates nothing and shows everything that is missing, at the fields. **Status:** done 2027-01-01

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The shared form and its bar take a press on an incomplete form — **DONE** | 25m | — |
| [t002](done/t002.md) | New service, all five types — **DONE** | 35m | t001 |
| [t003](done/t003.md) | New Postgres and New Key Value — **DONE** | 15m | t001 |
| [t004](done/t004.md) | New Build Source — **DONE** | 15m | t001 |
| [t005](done/t005.md) | New Blueprint — **DONE** | 15m | t001 |
| [t006](done/t006.md) | New Environment Group and New Sandbox Group — **DONE** | 10m | t001 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 10m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 10m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 30m | t008, t009 |

## Definition of done

- On each of the seven pages, a press on a form with two empty or wrong fields sends nothing, marks both, moves the focus to the first and shows the error line. A test holds this for each page that can have two, and for a web service and a cron job.
- Enter in a field does the same as the press.
- A complete form creates once, however often it is pressed while it is sent.
- [What still holds the button](#what-still-holds-the-button) holds it, with its reason beside it, and the error line never shows next to such a reason.
- Seen in Chromium on a built dashboard over the stand-in API. No check on production is needed: nothing outside the dashboard changes.

## Render

Read in Render's public bundle on 2027-01-01, not seen signed in. Each is a form whose button is off only while it sends. The focus on the first error is the form library's default (`shouldFocusError`), which none of them turns off.

| Form | An empty field reads | The line | First error |
| --- | --- | --- | --- |
| New service (`FieldWithLabel-BTXvdiZg.js`, `useNewServiceSaverInputs-B08U38U2.js`) | `Required`: Name, Build Command, Start Command, a cron job's Command and Schedule, a static site's Publish Directory. A disk: "Mount path is required" | There are errors above. Please fix them to continue. | scrolled to the middle of the page, and focused |
| New Postgres (`NewDatabase-Do2278FJ.js`) | Name: `name is a required field`, the validator's own default | the same | focused |
| New Key Value (`NewRedis-CRtDGXdD.js`) | as New Postgres | the same | focused |
| New Build Source (`NewArtifactSource-jAKLV6KW.js`) | "Name is required", "Language is required", "Branch is required", and "Build command is required" for every language but Docker | the same | focused |
| New Blueprint (`NewFromIAC-wve6g96I.js`) | Blueprint Name: `Required` | There are some errors above. Please fix them and try again. | focused |
| New Environment Group (`NewEnvGroup-Kj1AAfTw.js`) | Name: `Required` | none | focused |
| New Sandbox Group (`index-Df17s-O2.js`) | Name: `Required` | There's an error above. Please fix it to continue. (several: There are some errors above. Please fix them to continue.) | focused |

- **Before the first press** little is marked: the Name of a service or a Blueprint when its field is left, empty or in use, and a Postgres's Name as soon as it is emptied.
- **After it** each mark follows the typing. On New Postgres it waits for the next press.
- **Where the line is.** In the bar of a service, a Postgres and a Key Value it stands above the buttons, as a `role="alert"` (`useAutoGenerateProject-BtFz_fSg.js`). The other forms have it under the button.
- **Before a source is chosen** there is nothing to press. New service shows its form only after **Connect**, New Build Source dims its form and makes it inert, and New Blueprint shows **Deploy Blueprint** only once the file is planned.
- **New Project** keeps its button off while a name is empty, as bex's does. It is not part of this.

## bex today

`canSubmit` turns the button of `CreateActionBar` (`dashboard/src/common/components/create-form.tsx`) off until the form is complete, and `blocked` gives the first reason beside it. A disabled button cannot be reached by the keyboard, and a form with three empty fields says so one at a time.

## What the bar says

The fields say what is missing, so the line does not say it again. This replaces the sentences of [w3-routine/382](../382.md), which named the empty fields because the button was off.

| State | Button | Words in the bar |
| --- | --- | --- |
| The form is open, a field is empty | on | none |
| Pressed with empty or wrong fields | on | Render's line, until the last of them is right |
| [What still holds the button](#what-still-holds-the-button) | off | its reason, as today |
| Sending | off, with the spinner | none |

## What still holds the button

None of these is a field to fill in, and Render has no button to press in the first three.

- no source chosen, on New service, New Build Source and New Blueprint
- an image that is being checked or cannot be deployed
- a Blueprint's file being reviewed, or refused by the review, or with no branch to read it from
- the plans still loading
- a role that may not create, on New Build Source

## What must stay

- **Enter** ([w3-routine/351](../351.md)): it presses the page's button, once, and the fields with an Enter of their own keep it.
- **The two plan pages** (`update-plan-page.tsx`, `update-plan-confirm-page.tsx`) use the same bar and keep a disabled button, as [Render's do](../../../../docs/render-artifacts/workspace-plan-change.md).
- **A blank variable name** already follows Render (`useBlankEnvRowCheck`, w4/776).
- **The bar's height** while the image check or the review runs again (`reserve`, w1/184), and the loading frames' bars (w1/190).

## Source + Goal linkage

- **Source:** [w3-routine/385](../385.md), found by [w3-routine/382](../382.md), promoted 2027-01-01: Render's other create forms behave the same, so they come with it.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render parity is a task because every create page changes.
- **Expected outcome:** a customer who presses Deploy too early sees every missing field at once and stands in the first, by mouse or keyboard.
- **Why now:** these pages are where every resource starts, and w3-routine/382 has just rewritten the sentences this replaces.
