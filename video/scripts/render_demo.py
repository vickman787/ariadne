#!/usr/bin/env python3
"""Edit real captured scenes and local narration. No app simulation or network calls."""
import argparse
import json
import math
import os
from pathlib import Path
import re
import shutil
import subprocess


def binary(value=None):
    value = value or os.environ.get('FFMPEG_BINARY') or shutil.which('ffmpeg')
    if not value:
        try:
            import imageio_ffmpeg
            value = imageio_ffmpeg.get_ffmpeg_exe()
        except ImportError:
            raise RuntimeError('FFmpeg not found. Supply --ffmpeg or FFMPEG_BINARY.')
    return str(value)


def run(ff, args, cwd=None):
    r = subprocess.run([ff, '-hide_banner', '-y', *map(str, args)], cwd=cwd,
                       capture_output=True, text=True, encoding='utf-8', errors='replace')
    if r.returncode:
        raise RuntimeError(r.stderr[-2500:])
    return r


def info(ff, path):
    r = subprocess.run([ff, '-hide_banner', '-i', str(path)], capture_output=True,
                       text=True, encoding='utf-8', errors='replace')
    d = re.search(r'Duration: (\d+):(\d+):(\d+\.\d+)', r.stderr)
    if not d:
        raise ValueError('Cannot determine duration: ' + str(path))
    video = re.search(r'Video: .*? (\d{2,5})x(\d{2,5})(?:[ ,\[])', r.stderr)
    rate = re.search(r'([\d.]+) fps', r.stderr)
    return {'duration': int(d[1])*3600+int(d[2])*60+float(d[3]),
            'width': int(video[1]) if video else None,
            'height': int(video[2]) if video else None,
            'fps': float(rate[1]) if rate else None, 'metadata': r.stderr}


def ass_time(t):
    n = round(t*100)
    return f'{n//360000}:{n//6000%60:02}:{n//100%60:02}.{n%100:02}'


def srt_time(t):
    n = round(t*1000)
    return f'{n//3600000:02}:{n//60000%60:02}:{n//1000%60:02},{n%1000:03}'


def escape(text):
    # Keep narration as literal text, never ASS formatting instructions.
    return str(text).replace('\\', '/').replace('{', '(').replace('}', ')').replace('\n', r'\N')


def color(value):
    if not re.fullmatch(r'#[0-9a-fA-F]{6}', value):
        raise ValueError('Use a six digit hex color.')
    return '&H00'+value[5:7]+value[3:5]+value[1:3]


def cues(scene, audio_duration):
    if 'captions' in scene:
        return scene['captions']
    words = scene.get('narration', '').split()
    groups, current = [], []
    for word in words:
        if current and len(' '.join(current+[word])) > 68:
            groups.append(' '.join(current))
            current = []
        current.append(word)
    if current:
        groups.append(' '.join(current))
    length = sum(map(len, groups)) or 1
    t, result = 0, []
    for text in groups:
        end = t+audio_duration*len(text)/length
        result.append({'start': t, 'end': end, 'text': text})
        t = end
    return result


def check(ff, path, expected=None):
    meta = info(ff, path)
    # Decode both streams; count actual video frames rather than trusting MP4 duration.
    r = run(ff, ['-i', path, '-vf', 'blackdetect=d=0.3:pic_th=0.98:pix_th=0.05',
                 '-af', 'loudnorm=I=-16:TP=-1.5:LRA=8:print_format=json',
                 '-progress', 'pipe:1', '-f', 'null', '-'])
    frames = re.findall(r'^frame=(\d+)\s*$', r.stdout, re.M)
    frame_count = int(frames[-1]) if frames else None
    vd = frame_count/meta['fps'] if frame_count and meta['fps'] else None
    meter = re.search(r'\{\s*"input_i".*?\}', r.stderr, re.S)
    result = {'decode_passed': True, 'width': meta['width'], 'height': meta['height'],
              'fps': meta['fps'], 'container_duration': meta['duration'],
              'video_frames': frame_count, 'video_duration': vd,
              'black_intervals': re.findall(r'black_start:[^\r\n]+', r.stderr),
              'audio_meter': json.loads(meter[0]) if meter else None,
              'privacy_and_readability': 'Requires visual/source-range review, not established by decoding.'}
    if expected is not None:
        result['expected_duration'] = expected
        result['duration_passed'] = vd is not None and abs(vd-expected) <= 1/meta['fps']+.06
        if not result['duration_passed']:
            raise RuntimeError('Actual video frames do not cover the planned duration: '+str(result))
    return result


def render(ff, manifest, out):
    manifest, out = Path(manifest).resolve(), Path(out).resolve()
    data = json.loads(manifest.read_text(encoding='utf-8-sig'))
    scenes = data['scenes']
    if not scenes:
        raise ValueError('At least one recorded scene is required.')
    width, height, fps = int(data.get('width', 1920)), int(data.get('height', 1080)), int(data.get('fps', 30))
    band = int(data.get('caption_band', 120))
    if min(width, height, fps) <= 0 or width % 2 or height % 2 or not 40 <= band < height/2:
        raise ValueError('Invalid even output dimensions, frame rate, or caption band.')
    work = out.with_name(out.name+'.work')
    out.mkdir(parents=True, exist_ok=True)
    work.mkdir(parents=True, exist_ok=True)
    def local(value):
        p = (manifest.parent/str(value)).resolve()
        if not p.is_file():
            raise ValueError('Local media file missing: '+str(p))
        return p
    bg, accent = data.get('background', '#f7f6f2'), data.get('accent', '#244e3d')
    color(bg)
    ac = color(accent)
    size = max(16, round(height*0.032))
    ass = [f'''[Script Info]
ScriptType: v4.00+
PlayResX: {width}
PlayResY: {height}
WrapStyle: 0
[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Caption,Arial,{size},&H00FFFFFF,&H00FFFFFF,&H00222222,&H00222222,0,0,0,0,100,100,0,0,3,10,0,2,{width//10},{width//10},{band//3},1
Style: Chapter,Arial,{max(14,round(size*.7))},{ac},{ac},{color(bg)},{color(bg)},1,0,0,0,100,100,0,0,3,8,0,9,24,24,20,1
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text''']
    subtitles, script, total_frames = [], [], 0
    for i, scene in enumerate(scenes):
        source = local(scene['video'])
        sm = info(ff, source)
        a = float(scene.get('start', 0))
        b = float(scene.get('end', sm['duration']))
        if not sm['width'] or not 0 <= a < b <= sm['duration']+.05:
            raise ValueError('Scene has no video or an invalid source range: '+str(i))
        audio = local(scene['audio']) if scene.get('audio') else None
        if scene.get('narration', '').strip() and not audio:
            raise ValueError('Narrated scene needs real local narration audio: '+str(i))
        ad = info(ff, audio)['duration'] if audio else 0
        d = float(scene.get('duration', ad+.65 if audio else b-a))
        count = math.ceil(d*fps-1e-7)
        d = count/fps
        if d <= 0 or d+1/fps < ad:
            raise ValueError('Scene duration cuts off narration: '+str(i))
        start = total_frames/fps
        total_frames += count
        crop = ''
        if scene.get('crop'):
            x,y,w,h = map(int, scene['crop'])
            if min(x,y) < 0 or min(w,h) <= 0 or x+w > sm['width'] or y+h > sm['height']:
                raise ValueError('Crop is outside source frame: '+str(i))
            crop = f'crop={w}:{h}:{x}:{y},'
        speed = d/(b-a)
        vf = (f'trim=start={a}:end={b},setpts=PTS-STARTPTS,setpts={speed}*PTS,'
              f'{crop}scale={width}:{height}:force_original_aspect_ratio=decrease,'
              f'pad={width}:{height}:(ow-iw)/2:(oh-ih)/2:color={bg},setsar=1,'
              f'fps={fps},tpad=stop_mode=clone:stop_duration={d+1},format=yuv420p')
        run(ff, ['-i',source,'-an','-vf',vf,'-frames:v',count,'-c:v','libx264',
                 '-preset','fast','-crf','18',work/f'{i:03}.mp4'])
        ai = ['-i',audio] if audio else ['-f','lavfi','-i','anullsrc=r=48000:cl=stereo']
        run(ff, [*ai,'-af',f'loudnorm=I=-17:TP=-2:LRA=7,aresample=48000,'
                 f'aformat=channel_layouts=stereo,apad,atrim=duration={d},asetpts=PTS-STARTPTS',
                 '-t',d,'-c:a','pcm_s16le',work/f'{i:03}.wav'])
        for cue in cues(scene, ad or d):
            ca, cb = float(cue['start']), float(cue['end'])
            if not 0 <= ca < cb <= d+.01:
                raise ValueError('Caption is outside scene: '+str(i))
            text = str(cue['text'])
            ass.append(f'Dialogue: 1,{ass_time(start+ca)},{ass_time(start+cb)},Caption,,0,0,0,,{escape(text)}')
            subtitles.append(f'{len(subtitles)+1}\n{srt_time(start+ca)} --> {srt_time(start+cb)}\n{text}\n')
        if scene.get('chapter'):
            ass.append(f'Dialogue: 2,{ass_time(start)},{ass_time(start+d)},Chapter,,0,0,0,,{escape(scene["chapter"])}')
        script.append(scene.get('narration', ''))
        print(f'Rendered scene {i+1}/{len(scenes)} ({d:.2f}s)', flush=True)
    total = total_frames/fps
    if data.get('url'):
        ass.append(f'Dialogue: 2,{ass_time(max(0,total-8))},{ass_time(total)},Chapter,,0,0,0,,{escape(data["url"])}')
    (work/'captions.ass').write_text('\n'.join(ass), encoding='utf-8')
    for ext in ('mp4','wav'):
        (work/f'{ext}.txt').write_text('\n'.join(f"file '{i:03}.{ext}'" for i in range(len(scenes))), encoding='utf-8')
    run(ff, ['-f','concat','-safe','0','-i',work/'mp4.txt','-an','-c:v','copy',work/'picture.mp4'])
    run(ff, ['-f','concat','-safe','0','-i',work/'wav.txt','-c:a','pcm_s16le',work/'voice.wav'])
    if data.get('music'):
        music = local(data['music'])
        run(ff, ['-i',work/'voice.wav','-stream_loop','-1','-i',music,'-filter_complex',
                 '[1:a]loudnorm=I=-35:TP=-9:LRA=4,aresample=48000[m];'
                 '[0:a][m]amix=inputs=2:duration=first:normalize=0[a]',
                 '-map','[a]','-t',total,'-c:a','pcm_s16le',work/'mixed.wav'])
    else:
        shutil.copyfile(work/'voice.wav', work/'mixed.wav')
    run(ff, ['-i',work/'mixed.wav','-af',f'loudnorm=I=-16:TP=-1.5:LRA=8,aresample=48000,'
             f'apad,atrim=duration={total},afade=t=out:st={max(0,total-1)}:d=1',
             '-t',total,'-c:a','pcm_s16le',work/'sound.wav'])
    app_h = (height-band)//2*2
    app_w = int(app_h*width/height)//2*2
    # Work from a local safe ASS filename, avoiding Windows drive-letter escaping.
    run(ff, ['-i','picture.mp4','-i','sound.wav','-vf',
             f'scale={app_w}:{app_h},pad={width}:{height}:(ow-iw)/2:0:color={bg},'
             f'ass=captions.ass,tpad=stop_mode=clone:stop_duration={total+1}',
             '-frames:v',total_frames,'-t',total,'-c:v','libx264','-preset','fast','-crf','18',
             '-pix_fmt','yuv420p','-c:a','aac','-b:a','192k','-movflags','+faststart',out/'Demo.mp4'], cwd=work)
    (out/'Captions.srt').write_text('\n'.join(subtitles), encoding='utf-8')
    (out/'Voiceover.txt').write_text('\n\n'.join(script), encoding='utf-8')
    (out/'Description.txt').write_text(data.get('title','App demo')+'\n'+data.get('url','')+
        '\n\nAdd accurate voice/music attribution and relevant demo limitations before publishing.\n', encoding='utf-8')
    quality = check(ff, out/'Demo.mp4', total)
    quality['caption_timing'] = 'estimated where scene captions were not provided'
    (out/'Quality.json').write_text(json.dumps(quality, indent=2), encoding='utf-8')
    for i,t in enumerate((0,total/2,max(0,total-.2))):
        run(ff, ['-ss',t,'-i',out/'Demo.mp4','-frames:v','1',work/f'review-{i}.png'])
    print(json.dumps({'video':str(out/'Demo.mp4'),'duration':total,'resolution':[width,height]}))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest='command', required=True)
    r = sub.add_parser('render'); r.add_argument('manifest'); r.add_argument('--out',required=True); r.add_argument('--ffmpeg')
    c = sub.add_parser('check'); c.add_argument('video'); c.add_argument('--ffmpeg')
    args = parser.parse_args()
    if args.command == 'render':
        render(binary(args.ffmpeg), args.manifest, args.out)
    else:
        print(json.dumps(check(binary(args.ffmpeg), Path(args.video).resolve()), indent=2))
