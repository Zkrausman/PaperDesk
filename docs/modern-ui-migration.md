# Next Studio migration

Next Studio is an optional frontend migration preview. The classic editor remains the supported default, and `/studio-next/` stays isolated until its parity and acceptance gates are complete.

## Scope

Next Studio provides a modern shell and a subset of the classic editor's local workflows through the existing PaperDesk host. It does not introduce an account, hosted workspace, or separate rendering service. The classic editor remains available as a fallback.

The migration should preserve workspace data and the native 800×480 render contract. Browser appearance, navigation, and presentation controls must not silently change a saved page or device frame.

## Acceptance gates

Before changing the default editor, compare both interfaces on the same synthetic workspace and verify:

- page creation, ordering, widget editing, and validation;
- photo and calendar selection, curation, and recovery after errors;
- weather and astronomy settings, cached status, and offline behavior;
- themes, page schedules, weekly planning, setup, and backup/restore;
- save conflicts, unsaved-change guards, keyboard and dialog behavior;
- desktop, phone portrait, and phone landscape layouts, including keyboard and touch use;
- local preview and exported six-ink frame equivalence;
- packaged launch, static offline shell, update behavior, and accessibility.

Record which checks use source tests, an actual browser session, a packaged host, or a physical device. Passing one layer does not imply another. Keep the classic route available until every required workflow has been reviewed and the exact candidate has passed its applicable checks.

See the [acceptance matrix](bug-bash-matrix.md) for the review areas and the [host setup guide](host-setup.md) for optional candidate packaging.
