using Godot;
public partial class CsPlayback : AudioStreamPlayback
{
    public override bool _IsPlaying() => true;
    public override unsafe int _Mix(AudioFrame* buffer, float rateScale, int frames)
    {
        for (int i = 0; i < frames; i++) buffer[i] = default;
        return frames;
    }
}
