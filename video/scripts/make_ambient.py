#!/usr/bin/env python3
"""Create a quiet original ambient bed, using only the Python standard library."""
import argparse
import array
import math
from pathlib import Path
import sys
import wave


def make(path, seconds):
    if not 0 < seconds <= 7200:
        raise ValueError('Duration must be positive and at most two hours.')
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    rate = 16000
    chords = ((55,62,66,69), (52,59,62,67), (50,57,61,66), (48,55,59,64))
    frequencies = [[440*2**((note-69)/12) for note in chord] for chord in chords]
    with wave.open(str(path), 'wb') as f:
        f.setnchannels(2); f.setsampwidth(2); f.setframerate(rate)
        for first in range(0, math.ceil(seconds*rate), rate):
            block = array.array('h')
            for n in range(first, min(first+rate, math.ceil(seconds*rate))):
                t = n/rate
                k, phase = int(t//8), t % 8
                env = min(phase/1.2, 1)*min((8-phase)/1.8, 1)
                pad = sum(math.sin(2*math.pi*hz*t) for hz in frequencies[k%4])*.0035*env
                step = int(t//2)
                elapsed = t % 2
                hz = frequencies[k%4][step%4]*2
                pluck = math.sin(2*math.pi*hz*t)*math.exp(-elapsed/0.65)*(1-math.exp(-elapsed*40))*.003
                fade = min(t/2, 1)*min(max(seconds-t,0)/min(4,seconds), 1)
                value = (pad+pluck)*fade
                pan = math.sin(t*.13)*.2
                block.extend((int(value*(1-pan)*32767), int(value*(1+pan)*32767)))
            if sys.byteorder != 'little':
                block.byteswap()
            f.writeframes(block.tobytes())
    print(f'Original stereo ambient music: {seconds:g}s, {path}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output'); parser.add_argument('--seconds',type=float,required=True)
    a = parser.parse_args()
    make(a.output, a.seconds)
