# vary.py MODE: change the installed Gradle template of the game (cfg, reb, both, rm)
import sys,re
m=sys.argv[1];r='game/android/build/'
if m in('cfg','both'):
    p=r+'src/main/AndroidManifest.xml';s=open(p).read()
    s,n=re.subn(r'(android:configChanges=")([^"]*)"',r'\1\2|mcc|mnc|touchscreen|fontScale|fontWeightAdjustment|colorMode|grammaticalGender'+('' if len(sys.argv)<3 else '|assetsPaths')+'"',s,count=1);assert n==1;open(p,'w').write(s)
if m in('reb','both'):
    p=r+'src/main/java/com/godot/game/BlaziumApp.java';s=open(p).read()
    def ins(a,b):
        global s
        assert s.count(a)==1,(a,s.count(a));s=s.replace(a,a+b)
    ins('public class BlaziumApp extends BlaziumActivity {\n','\tprivate boolean rebuilt = false;\n\tprivate boolean mainLoopStarted = false;\n\n')
    ins('public void onCreate(Bundle savedInstanceState) {\n','\t\trebuilt = savedInstanceState != null;\n')
    ins('super.onGodotMainLoopStarted();\n','\t\tmainLoopStarted = true;\n')
    ins('public void onGodotForceQuit(Godot instance) {\n','\t\tif (rebuilt && !mainLoopStarted) {\n\t\t\tLog.v("BLAZIUM", "T348 start the app again");\n\t\t\trunOnUiThread(() -> app.blazium.godot.utils.ProcessPhoenix.triggerRebirth(this));\n\t\t\treturn;\n\t\t}\n')
    open(p,'w').write(s)
if m=='rm':
    open(r+'build.gradle','a').write(r'''
tasks.matching { it.name == 'preBuild' }.configureEach { doFirst {
  fileTree('src').matching { include '**/AndroidManifest.xml'; exclude 'main/**' }.each { f ->
    def t = f.text; def k = '<activity android:name="com.godot.game.BlaziumApp"'
    if (!t.contains(k) || t.contains('tools:node="remove" />\n        ' + k)) return
    println "T348 remove lines in ${f}"
    f.text = t.replace(k, '<activity-alias android:name="com.godot.game.app.BlaziumAppLauncher" android:targetActivity="com.godot.game.app.BlaziumApp" tools:node="remove" />\n        <activity android:name="com.godot.game.app.BlaziumApp" tools:node="remove" />\n        ' + k)
  } } }
''')
