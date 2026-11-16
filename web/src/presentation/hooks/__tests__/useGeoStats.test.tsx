import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { useGeoStats } from '../useGeoStats';

const mocks = vi.hoisted(() => ({ triggerGeo: vi.fn(), groupGeo: vi.fn() }));

vi.mock('@/infrastructure/repositories', () => ({
  eventRepository: { getGeo: mocks.triggerGeo },
}));
vi.mock('@/infrastructure/api/groupApi', () => ({ groupApi: { getGeo: mocks.groupGeo } }));

const wrapper = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    {children}
  </QueryClientProvider>
);

const geo = { countries: { FR: 1 }, cities: [] };

describe('useGeoStats', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.triggerGeo.mockResolvedValue(geo);
    mocks.groupGeo.mockResolvedValue(geo);
  });

  it('uses the trigger geo endpoint for a trigger scope', async () => {
    const params = { from: 'now-24h' };
    const { result } = renderHook(() => useGeoStats('trigger', 't1', params), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(geo));
    expect(mocks.triggerGeo).toHaveBeenCalledWith('t1', params);
    expect(mocks.groupGeo).not.toHaveBeenCalled();
  });

  it('uses the group geo endpoint for a group scope', async () => {
    const params = { from: 'now-24h' };
    const { result } = renderHook(() => useGeoStats('group', 'g1', params), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(geo));
    expect(mocks.groupGeo).toHaveBeenCalledWith('g1', params);
    expect(mocks.triggerGeo).not.toHaveBeenCalled();
  });

  it('does not fetch without a scope id', () => {
    renderHook(() => useGeoStats('trigger', undefined), { wrapper });
    expect(mocks.triggerGeo).not.toHaveBeenCalled();
  });
});
