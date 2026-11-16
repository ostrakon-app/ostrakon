import { unmatchedCount } from '../geoModel';

describe('unmatchedCount', () => {
  it('sums the countries without a known shape', () => {
    expect(unmatchedCount({ FR: 10, XX: 7, ZZ: 3 }, new Set(['FR']))).toBe(10);
  });

  it('ignores empty buckets and returns 0 when everything is known', () => {
    expect(unmatchedCount({ FR: 10, XX: 0 }, new Set(['FR']))).toBe(0);
  });
});
