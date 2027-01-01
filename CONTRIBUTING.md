# Contributing

1. Open an issue or discuss the change first for non-trivial work.
2. Keep the UI native to MyGo (`github.com/egoist/mygo/ui`). Do not add a
   browser, WebView, Electron, Tauri, React or JavaScript frontend.
3. Keep packages separated: the UI does not parse books, and the reader
   does not decode audio. Playback stays behind its interface.
4. Run the checks before opening a pull request:

   ```sh
   ./scripts/test.sh
   ```

   CI runs the same script on every push and pull request, then builds the
   Linux package. All checks must pass before a merge.

5. Keep tests hermetic: temporary directories and fakes. Do not call the
   network, `ffmpeg` or the speech model from tests.
6. Bump `version` in `mygo.json` and add the matching section to
   `CHANGELOG.md` for every user-visible change.
7. Never commit generated builds (`build/`), models, audio, keys or user
   data.
8. By contributing you agree your changes are licensed under
   AGPL-3.0-or-later.
