import { formatDateForApi, formatDateForInput, parseDateFromInput } from '../dateRange';

// Days of the daylight saving changes of 2026 are listed with their zone.
const ZONES: { zone: string; offset: number; days: string[] }[] = [
  { zone: 'UTC', offset: 0, days: ['2026-06-15', '2026-01-01'] },
  { zone: 'Europe/Paris', offset: -120, days: ['2026-06-15', '2026-03-29', '2026-10-25'] },
  { zone: 'Pacific/Kiritimati', offset: -840, days: ['2026-06-15', '2026-01-01'] },
  { zone: 'America/Los_Angeles', offset: 420, days: ['2026-06-15', '2026-03-08', '2026-11-01'] },
];

describe.each(ZONES)('date inputs in $zone', ({ zone, offset, days }) => {
  beforeEach(() => {
    vi.stubEnv('TZ', zone);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('runs in that timezone', () => {
    expect(new Date('2026-06-15T12:00:00Z').getTimezoneOffset()).toBe(offset);
  });

  it.each(days)('shows %s from just after to just before local midnight', (day) => {
    const [year, month, date] = day.split('-').map(Number);

    expect(formatDateForInput(new Date(year, month - 1, date, 0, 0, 0, 1))).toBe(day);
    expect(formatDateForInput(new Date(year, month - 1, date, 23, 59, 59, 999))).toBe(day);
  });

  it.each(days)('keeps %s through a parse and format round trip', (day) => {
    const parsed = parseDateFromInput(day);

    expect(parsed.getHours()).toBe(0);
    expect(formatDateForInput(parsed)).toBe(day);
  });

  it('still sends an ISO instant to the API', () => {
    const parsed = parseDateFromInput(days[0]);

    expect(formatDateForApi(parsed)).toBe(parsed.toISOString());
  });
});
