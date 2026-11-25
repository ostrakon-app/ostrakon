import { render, screen } from '@testing-library/react';
import '@/shared/i18n';

// The legacy key is migrated when the module loads, so each test imports a fresh copy.
const loadPage = async () => {
  vi.resetModules();
  return (await import('../NotificationsPage')).NotificationsPage;
};

describe('NotificationsPage storage key', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('takes over the preferences saved under bc-notification-preferences', async () => {
    localStorage.setItem(
      'bc-notification-preferences',
      JSON.stringify({ weeklyDigest: true, triggerAlerts: false }),
    );

    const NotificationsPage = await loadPage();
    render(<NotificationsPage />);

    const switches = screen.getAllByRole('switch');
    expect(switches[0]).not.toBeChecked(); // triggerAlerts, saved off (default on)
    expect(switches[1]).toBeChecked(); // weeklyDigest, saved on (default off)
    expect(localStorage.getItem('bc-notification-preferences')).toBeNull();
    expect(JSON.parse(localStorage.getItem('os-notification-preferences') ?? '{}').weeklyDigest).toBe(true);
  });

  it('saves a change under os-notification-preferences only', async () => {
    const NotificationsPage = await loadPage();
    render(<NotificationsPage />);

    screen.getAllByRole('switch')[0].click();

    expect(JSON.parse(localStorage.getItem('os-notification-preferences') ?? '{}').triggerAlerts).toBe(false);
    expect(localStorage.getItem('bc-notification-preferences')).toBeNull();
  });
});
