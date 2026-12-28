import os, pathlib, re, subprocess as sp, sys
root = pathlib.Path.cwd()
editor = next(p for p in (root / sys.argv[1]).rglob("blazium.linuxbsd.editor*mono*") if p.is_file())
expect_clean = sys.argv[2] == "clean"
editor.chmod(0o755)
nupkgs = next((root / sys.argv[1]).rglob("nupkgs"))
game = root / "game"
sdk = "Blazium.NET.Sdk"
version = next(nupkgs.glob(sdk + ".*.nupkg")).name[len(sdk) + 1:-6]
(game / "project.godot").write_text('config_version=5\n[application]\nconfig/name="Exit"\nrun/main_scene="res://main.tscn"\nconfig/features=PackedStringArray("C#")\n[dotnet]\nproject/assembly_name="Exit"\n')
(game / "main.tscn").write_text('[gd_scene load_steps=2 format=3]\n[ext_resource type="Script" path="res://main.gd" id="1"]\n[node name="Main" type="Node"]\nscript = ExtResource("1")\n')
(game / "Exit.sln").write_text('Microsoft Visual Studio Solution File, Format Version 12.00\nProject("{FAE04EC0-301F-11D3-BF4B-00C04F79EFBC}") = "Exit", "Exit.csproj", "{5B8E1F0A-3C52-4E0D-9F7B-2D6A1C4E8F90}"\nEndProject\nGlobal\nGlobalSection(SolutionConfigurationPlatforms) = preSolution\nDebug|Any CPU = Debug|Any CPU\nEndGlobalSection\nGlobalSection(ProjectConfigurationPlatforms) = postSolution\n{5B8E1F0A-3C52-4E0D-9F7B-2D6A1C4E8F90}.Debug|Any CPU.ActiveCfg = Debug|Any CPU\n{5B8E1F0A-3C52-4E0D-9F7B-2D6A1C4E8F90}.Debug|Any CPU.Build.0 = Debug|Any CPU\nEndGlobalSection\nEndGlobal\n')
(game / "nuget.config").write_text(f'<configuration><packageSources><add key="engine" value="{nupkgs}" /></packageSources></configuration>\n')
def frameworks():
    import zipfile
    names = zipfile.ZipFile(next(nupkgs.glob("BlaziumSharp.*.nupkg"))).namelist()
    return sorted({n.split("/")[1] for n in names if n.startswith("lib/")})
framework = frameworks()[-1]
print("framework", framework)
(game / "Exit.csproj").write_text(f'<Project Sdk="{sdk}/{version}"><PropertyGroup><TargetFramework>{framework}</TargetFramework><EnableDynamicLoading>true</EnableDynamicLoading><AllowUnsafeBlocks>true</AllowUnsafeBlocks></PropertyGroup></Project>\n')
def run(*args, **env):
    r = sp.run([editor, "--headless", *args], env={**os.environ, **env}, stdout=sp.PIPE, stderr=sp.STDOUT, timeout=300)
    return r.returncode, r.stdout.decode(errors="replace")
print(run("--version")[1])
sp.run([editor, "--headless", "--dump-gdextension-interface"], cwd=root, timeout=120)
sp.run(["gcc", "-shared", "-fPIC", "-g", "-w", "-I.", "ext.c", "-o", "game/ext.so"], check=True)
(game / "ext.gdextension").write_text('[configuration]\nentry_symbol = "ext_init"\ncompatibility_minimum = "4.2"\n[libraries]\nlinux.x86_64 = "res://ext.so"\n')
sp.run(["dotnet", "build", "Exit.csproj", "-c", "Debug", "-v", "q"], cwd=game, check=True)
code, log = run("--path", str(game), "--import")
print("import", code, log[-1500:])
bad = 0
modes = ["plain", "gd_attached", "gd_effect", "cs_attached", "cs_effect", "ext"]
for mode in modes:
    for state in ["active", "stop", "pause"]:
        codes, late, started, crash = [], 0, 0, ""
        for n in range(6):
            code, log = run("--path", str(game), MODE=mode, STATE=state)
            codes.append(code)
            late += "EXT LATE" in log
            started += f"STARTED {mode} {state} playing true" in log
            if code or "handle_crash" in log:
                crash = log
        ok = codes == [0] * 6 and not late and started == 6
        bad += not ok
        print("OK " if ok else "BAD", mode, state, "exit codes", codes, "late", late, "started", started)
        if not ok:
            print("\n".join((crash or log).splitlines()[-28:]))
print("BAD CASES", bad)
if expect_clean and bad:
    sys.exit(1)
