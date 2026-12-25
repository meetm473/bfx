import { describe, expect, it } from 'vitest';
import { formatBytes, timestampedName } from './format';

describe('formatBytes', () => {
  it.each([
    [0, '0 B'],
    [512, '512 B'],
    [1023, '1023 B'],
    [1024, '1.0 KB'],
    [1536, '1.5 KB'],
    [5450919, '5.2 MB'],
    [1073741824, '1.0 GB'],
    [1099511627776, '1.0 TB']
  ])('formats %d as %s', (bytes, expected) => {
    expect(formatBytes(bytes)).toBe(expected);
  });
});

describe('timestampedName', () => {
  it('names the file by local date and time only, keeping the extension', () => {
    const date = new Date(2026, 11, 24, 16, 49, 3);
    expect(timestampedName('photo.jpg', date)).toBe('20261224_164903.jpg');
  });

  it('zero-pads fields', () => {
    const date = new Date(2026, 0, 2, 3, 4, 5);
    expect(timestampedName('x.png', date)).toBe('20260102_030405.png');
  });

  it('drops long random camera temp names', () => {
    const date = new Date(2026, 11, 24, 16, 52, 32);
    expect(timestampedName('17981599448253843890726032467993.jpg', date)).toBe(
      '20261224_165232.jpg'
    );
  });

  it('omits the extension when the original has none', () => {
    const date = new Date(2026, 11, 24, 16, 49, 3);
    expect(timestampedName('photo', date)).toBe('20261224_164903');
  });
});
