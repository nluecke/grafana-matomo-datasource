import { formatSegmentValue } from './datasource';

describe('formatSegmentValue', () => {
  it('URL-encodes values so they cannot break out of the segment condition', () => {
    expect(formatSegmentValue('/products?a=1;b')).toBe('%2Fproducts%3Fa%3D1%3Bb');
    expect(formatSegmentValue('de')).toBe('de');
  });

  it('joins several values with a comma', () => {
    expect(formatSegmentValue(['de', 'at,ch'])).toBe('de,at%2Cch');
  });
});
