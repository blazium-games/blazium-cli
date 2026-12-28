using Godot;
public partial class CsEffectInstance : AudioEffectInstance
{
    public override bool _ProcessSilence() => true;
    public override unsafe void _Process(void* source, AudioFrame* destination, int frames)
    {
        for (int i = 0; i < frames; i++) destination[i] = default;
    }
}
