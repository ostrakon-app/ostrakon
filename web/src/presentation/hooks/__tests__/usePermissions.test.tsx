import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import React from 'react';
import { useHasManagePermission, useUserPermissions } from '../usePermissions';
import { useAuthStore } from '../../stores/authStore';
import { triggerRepository } from '@/infrastructure/repositories';
import { eventRepository } from '@/infrastructure/repositories';
import { triggerAccessApi } from '@/infrastructure/api/triggerAccessApi';
import { Trigger, TriggerWithStats } from '@/domain/entities/Trigger';
import { TriggerAccess } from '@/domain/entities/TriggerAccess';

// Mock repositories
vi.mock('@/infrastructure/repositories', () => ({
  triggerRepository: {
    getAll: vi.fn(),
    getById: vi.fn(),
  },
  eventRepository: {
    getStats: vi.fn(),
  },
  apiKeyRepository: {},
  authRepository: {},
  publicTriggerRepository: {},
}));

// Mock triggerAccessApi
vi.mock('@/infrastructure/api/triggerAccessApi', () => ({
  triggerAccessApi: {
    list: vi.fn(),
    grant: vi.fn(),
    revoke: vi.fn(),
  },
}));

// Mock triggerModel to pass through
vi.mock('@/domain/models/triggerModel', () => ({
  enrichTriggerWithStats: (trigger: Trigger, buckets: unknown[]) => ({
    ...trigger,
    count: 0,
    trend: [],
    buckets,
    totalTriggers: '0',
    colorClass: '',
    bgClass: '',
    strokeColor: '',
    icon: '',
  }),
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

const mockTrigger: Trigger = {
  id: 'trigger-1',
  name: 'Test Trigger',
  slug: 'test-trigger',
  color: '#000',
  tags: [],
  accountId: 'user-1',
  createdAt: '2024-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 10,
  groupId: null,
};

const makeTriggerWithStats = (trigger: Trigger): TriggerWithStats => ({
  ...trigger,
  count: 0,
  trend: [],
  buckets: [],
  totalTriggers: '0',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: '',
});

const mockAccessList: TriggerAccess[] = [
  {
    id: 'access-1',
    triggerId: 'trigger-1',
    accountId: 'user-2',
    permissions: ['read', 'manage'],
    grantedAt: '2024-01-01T00:00:00Z',
    grantedBy: 'user-1',
  },
];

describe('useHasManagePermission', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      isAuthenticated: false,
      _hasHydrated: false,
    });
  });

  it('returns hasManagePermission=true when user is the owner', async () => {
    useAuthStore.setState({
      account: { id: 'user-1', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue([]);

    const { result } = renderHook(() => useHasManagePermission('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.hasManagePermission).toBe(true);
    expect(result.current.isOwner).toBe(true);
  });

  it('returns hasManagePermission=true when user has manage access', async () => {
    useAuthStore.setState({
      account: { id: 'user-2', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue(mockAccessList);

    const { result } = renderHook(() => useHasManagePermission('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.hasManagePermission).toBe(true);
    expect(result.current.isOwner).toBe(false);
  });

  it('returns hasManagePermission=false when user has no manage access', async () => {
    useAuthStore.setState({
      account: { id: 'user-3', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    const limitedAccess: TriggerAccess[] = [
      {
        id: 'access-2',
        triggerId: 'trigger-1',
        accountId: 'user-3',
        permissions: ['read'],
        grantedAt: '2024-01-01T00:00:00Z',
        grantedBy: 'user-1',
      },
    ];

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue(limitedAccess);

    const { result } = renderHook(() => useHasManagePermission('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.hasManagePermission).toBe(false);
    expect(result.current.isOwner).toBe(false);
  });
});

describe('useUserPermissions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      isAuthenticated: false,
      _hasHydrated: false,
    });
  });

  it('returns all permissions for owner', async () => {
    useAuthStore.setState({
      account: { id: 'user-1', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue([]);

    const { result } = renderHook(() => useUserPermissions('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.isOwner).toBe(true);
    expect(result.current.permissions).toEqual([
      'read', 'stats', 'hit', 'write', 'delete', 'share', 'transfer', 'manage',
    ]);
    expect(result.current.hasPermission('delete')).toBe(true);
  });

  it('returns specific permissions for non-owner', async () => {
    useAuthStore.setState({
      account: { id: 'user-2', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue(mockAccessList);

    const { result } = renderHook(() => useUserPermissions('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.isOwner).toBe(false);
    expect(result.current.permissions).toEqual(['read', 'manage']);
    expect(result.current.hasPermission('read')).toBe(true);
    expect(result.current.hasPermission('delete')).toBe(true); // manage implies all
  });

  it('returns empty permissions for user with no access entry', async () => {
    useAuthStore.setState({
      account: { id: 'user-3', plan: 'free', limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false }, createdAt: '2024-01-01' },
    });

    vi.mocked(triggerRepository.getById).mockResolvedValue(mockTrigger);
    vi.mocked(eventRepository.getStats).mockResolvedValue({ triggerId: 'trigger-1', total: 0, from: '', to: '', buckets: [] });
    vi.mocked(triggerAccessApi.list).mockResolvedValue([]);

    const { result } = renderHook(() => useUserPermissions('trigger-1'), {
      wrapper: createWrapper(),
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.permissions).toEqual([]);
    expect(result.current.hasPermission('read')).toBe(false);
  });
});
