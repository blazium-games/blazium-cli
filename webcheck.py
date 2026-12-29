import http.server
import os
import threading
import subprocess
from pathlib import Path
from playwright.sync_api import sync_playwright

root = Path.cwd()
out = root / "evidence/web"
out.mkdir(parents=True, exist_ok=True)
project = root / "webprobe"
build = root / "web-build"
build.mkdir()
editor = root / "release/editor"
home = root / "web-home"
home.mkdir()
env = {"PATH": os.environ["PATH"], "HOME": str(home), "LANG": "C.UTF-8"}
(project / "export_presets.cfg").write_text(f"""[preset.0]
name="Web"
platform="Web"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.0.options]
custom_template/debug="{root}/release/web.zip"
variant/extensions_support=false
variant/thread_support=false
html/experimental_virtual_keyboard=false
""")
for label, args in [("import", ["--import"]), ("export", ["--export-debug", "Web", build / "index.html"])]:
    with (out / (label+".log")).open("w") as log:
        subprocess.run([editor, "--headless", "--path", project, *args], env=env, stdout=log,
                       stderr=subprocess.STDOUT, timeout=120, check=True)
class Handler(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(build), **kwargs)
    def end_headers(self):
        self.send_header("Cross-Origin-Opener-Policy", "same-origin")
        self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
        super().end_headers()

with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server, sync_playwright() as pw:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/"
    browser = pw.chromium.launch(channel="chrome", headless=True, args=["--enable-unsafe-swiftshader","--use-angle=swiftshader"])
    page = browser.new_page(viewport={"width": 880, "height": 520}, service_workers="block")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(url) else route.abort())
    page.add_init_script(path="host.js")
    log = []
    page.on("console", lambda msg: log.append(msg.text))
    page.on("pageerror", lambda err: log.append(str(err)))
    try:
        page.goto(url)
        for _ in range(240):
            page.wait_for_timeout(250)
            if any("LOBBY_RESULT" in line for line in log):
                break
        page.wait_for_timeout(500)
        assert any("LOBBY_RESULT PASS" in line for line in log), log[-15:]
        assert sum("LOBBY_TEST " in line for line in log) == 11
    finally:
        (out/"browser.log").write_text("\n".join(log))
        page.screenshot(path=str(out/"lobby.png"))
        browser.close()
        server.shutdown()

