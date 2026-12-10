#!/usr/bin/env python3
"""Optional Speech API adapter. Model and voice must be selected from current docs."""
import argparse
import json
import os
from pathlib import Path
import sys
import urllib.error
import urllib.request


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('manifest'); p.add_argument('--model', required=True)
    p.add_argument('--voice', required=True); p.add_argument('--out', required=True)
    p.add_argument('--output-manifest', required=True)
    p.add_argument('--instructions', default='Natural professional product narrator. Clear, warm, grounded English, moderate pace, consistent delivery. Avoid a sales announcer tone.')
    a = p.parse_args()
    key = os.environ.get('OPENAI_API_KEY')
    if not key:
        raise ValueError('Set OPENAI_API_KEY in the process environment, not a command argument.')
    source, dest, folder = Path(a.manifest).resolve(), Path(a.output_manifest).resolve(), Path(a.out).resolve()
    if source == dest:
        raise ValueError('Use a separate output manifest to preserve the original.')
    data = json.loads(source.read_text(encoding='utf-8-sig'))
    folder.mkdir(parents=True, exist_ok=True)
    if data.get('music'):
        data['music'] = str((source.parent/data['music']).resolve())
    for i, scene in enumerate(data['scenes']):
        scene['video'] = str((source.parent/scene['video']).resolve())
        text = scene.get('narration', '').strip()
        if not text:
            if scene.get('audio'):
                scene['audio'] = str((source.parent/scene['audio']).resolve())
            continue
        target = folder/f'voice-{i:03}.wav'
        if not target.exists():
            payload = json.dumps({'model':a.model,'voice':a.voice,'input':text,
                                  'response_format':'wav','instructions':a.instructions}).encode()
            request = urllib.request.Request('https://api.openai.com/v1/audio/speech',
                data=payload, headers={'Authorization':'Bearer '+key,'Content-Type':'application/json'}, method='POST')
            try:
                with urllib.request.urlopen(request, timeout=120) as response:
                    audio = response.read()
            except urllib.error.HTTPError as e:
                raise RuntimeError(f'Speech scene {i+1} failed, HTTP {e.code}. Check model access and billing. No error body or key was printed.') from None
            if len(audio) < 44 or not audio.startswith(b'RIFF'):
                raise RuntimeError('Provider did not return the requested WAV audio.')
            target.write_bytes(audio)
        scene['audio'] = str(target)
        print(f'Narration scene {i+1} ready.', flush=True)
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(json.dumps(data, indent=2), encoding='utf-8')
    print('Wrote voiced manifest. Add the appropriate synthetic voice disclosure to the delivery description.')


if __name__ == '__main__':
    try:
        main()
    except Exception as e:
        print(str(e), file=sys.stderr)
        sys.exit(1)
