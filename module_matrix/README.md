# Public editor module tests

After the workflow lands on the default branch, use GitHub CLI to run a release comparison.

```sh
gh workflow run module-matrix.yml -R blazium-games/blazium-cli -f version=0.9.155
```

Open the **Public module tests** run summary for a project-by-project table alongside 0.9.83. The selected version must have public standard Linux x86_64 and Windows 64-bit editor ZIPs on GitHub. The workflow checks each release asset digest before extracting it. Each job uses an ephemeral GitHub-hosted runner. Only the public repository can run this workflow.

Both versions use the same commits listed in `projects.json`. To refresh a test project, review the changes in its public `blazium-games/<name>_module_tests` repository and replace its commit with the full SHA. Update the platform and editor flags in `matrix.py` when adding a project. The three Windows-specific modules are identified by their engine build rules. Retired projects and modules absent from the standard releases keep their own rows.

Tests run headlessly in separate application data directories with loopback available. On Linux the test step uses a network namespace. On Windows outbound firewall rules cover the downloaded executables. JustAACP uses the pinned public CLI and a local Python mock agent. The crash reporter fixture explicitly opts into a local test dump for the duration of its check. Only text logs, result JSON and editor digests go to the run artifacts.

A zero exit requires a recognized completion summary without script errors. Runtime failures, assertion failures, timeouts and crashes remain visible even if a project prints a successful summary first. A target failure or missing job fails the comparison. For individual pending assertions and details of failures, inspect the corresponding module log in the artifacts.

Run `python -m unittest discover module_matrix` to check result classification without an editor.
