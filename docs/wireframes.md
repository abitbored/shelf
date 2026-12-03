# Responsive wireframes

## Desktop · search and save

```text
Shelf    Continue    Library    [ Search titles… ]    Settings
-------------------------------------------------------------
Search   [Loom__________]   All / Movies / TV / Books / Games
[cover]  Loom at Low Tide    Movie · 2014 · Mira Pell   [Save]
[cover]  Loom at Low Tide    Movie · 2023 · Ivo Lark    [Save]
[ —   ]  Loom at Low Tide    Series · 2022              [Save]
```

Save updates that row to Saved, announces the result, and keeps focus in place. Show an empty-state message after a successful search with zero matches. During a partial outage, keep healthy and local rows visible and name the unavailable source. Show loading separately.

## Desktop · resume and track

```text
Continue                                      [Search / Add]
[cover] Loom at Low Tide · Series · S0 E2      [Update]
Recently updated                               [View library]

Library   [Type ▾] [Status ▾] [Recent ▾]        Grid / List
Title                    Creator       Status       Progress
Loom at Low Tide         Uma Rill      In progress  S0 E2

Title detail                                Track
[cover] Loom at Low Tide · Series            Status   [In progress ▾]
        2022 · Uma Rill · Source             Bookmark [S0] [E2]
                                             Rating   [Clear]
Public reviews                               My review [Edit]
[Reveal spoiler]                             [Save changes]
```

Library filters and sort live in the URL. Quick edits restore focus and scroll. Movie tracking exposes status only for progress. Books show percentage and games show hours and minutes. Personal reviews default to private. A public review permalink shows handle, date, title, and a report action. A spoiler reveal fetches the body on demand.

## Mobile · 320 CSS px

```text
Shelf                 Settings
Continue
Loom at Low Tide
Series · S0 E2        [Update]
------------------------------
Continue    Library    Search

Update progress        [Close]
Status       [In progress ▾]
Season [0]     Episode [2]
[Cancel]       [Save changes]
```

Stack result metadata and actions on narrow screens. The quick-edit sheet returns focus to its trigger. Retain drafts on errors, including after loading a newer revision. Check labelled controls, visible focus, 44 px primary targets, 200% zoom, and keyboard navigation. Signed-out home offers Sign in and Explore demo. Demo screens omit write controls. Settings groups handle, export and confirmed deletion; footer navigation exposes Credits.
