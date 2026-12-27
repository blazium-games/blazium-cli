using System;
using GodotTools.Export;
foreach (var editor in new[] { "149", "155" })
foreach (var package in new[] { "149", "155" })
{
    try
    {
        ManagedCallbackLayout.Validate($"editor{editor}.dll", $"package{package}.dll");
        if (editor != package)
            throw new Exception("mismatch accepted");
        Console.WriteLine($"PASS matching {editor}");
    }
    catch (InvalidOperationException e) when (editor != package && e.Message.Contains("NUGET_PACKAGES"))
    {
        Console.WriteLine($"PASS rejected {package} with {editor} - {e.Message}");
    }
}
