# Public editor module tests

After the workflow lands on the default branch, use GitHub CLI to run a release comparison.

```sh
gh workflow run module-matrix.yml -R blazium-games/blazium-cli -f version=0.9.193
```

Open the **Public module tests** run summary for a project-by-project table alongside 0.9.83. The selected version must have public standard Linux x86_64 and Windows 64-bit editor ZIPs on GitHub. The workflow checks each release asset digest before extracting it. Each job uses an ephemeral GitHub-hosted runner. Only the public repository can run this workflow.

Both versions use the same commits listed in `projects.json`. To refresh a test project, review the changes in its public `blazium-games/<name>_module_tests` repository and replace its commit with the full SHA. Update the platform and editor flags in `matrix.py` when adding a project. The three Windows-specific modules are identified by their engine build rules. Retired projects and modules absent from the standard releases keep their own rows.

Tests run headlessly in separate application data directories with loopback available. On Linux the test step uses a network namespace. On Windows outbound firewall rules cover the downloaded executables. JustAACP uses the pinned public CLI and a local Python mock agent. The crash reporter fixture explicitly opts into a local test dump for the duration of its check. Only text logs, result JSON and editor digests go to the run artifacts.

A zero exit requires a recognized completion summary without script errors. Runtime failures, assertion failures, timeouts and crashes remain visible even if a project prints a successful summary first. An unexpected target failure or missing job fails the comparison. For individual pending assertions and details of failures, inspect the corresponding module log in the artifacts.

Run `python -m unittest discover module_matrix` to check result classification without an editor.

## Movie Maker check

Add `-f movie=true` to check AVI recordings on the selected Linux editor. This reuses the verified editor in a separate loopback-only environment. It stops the scene through the editor, compares the index to each audio and video chunk, and uses FFmpeg to decode the frames. The movie-recording artifact contains the log and a first and last frame comparison on success. Older editors that count alignment bytes in the index will fail this check.

The justamcp and justamcp_editor rows run the same pinned tests in game and editor mode using separate project copies and user directories. Both results count toward the comparison.

The 0.9.182 comparison recognizes two known JustAMCP failures on the original editor archives and pinned fixture only. Standalone mode crashes on the editor state call (#1228). The Linux editor cannot set permissions on the staged configuration (#1303). The table labels these failures and excludes them from the passing totals. A different failure, missing evidence, changed fixture or newer release receives no exception.
