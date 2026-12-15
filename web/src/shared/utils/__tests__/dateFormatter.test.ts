import i18n from '@/shared/i18n';
import { formatDate } from '../dateFormatter';

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('formatDate follows the app language', () => {
  const recent = () => new Date(Date.now() - 18_000);

  it('renders relative dates in English when the UI is English', async () => {
    await i18n.changeLanguage('en');
    expect(formatDate(recent(), 'relative')).toMatch(/ago/);
  });

  it('renders relative dates in French when the UI is French', async () => {
    await i18n.changeLanguage('fr');
    expect(formatDate(recent(), 'relative')).toMatch(/il y a/);
  });

  it('renders absolute dates in the app language', async () => {
    const date = new Date('2026-11-15T10:30:00Z');
    await i18n.changeLanguage('en');
    expect(formatDate(date, 'absolute')).toContain('November');
    await i18n.changeLanguage('fr');
    expect(formatDate(date, 'absolute')).toContain('novembre');
  });

  it('accepts an explicit locale', () => {
    expect(formatDate(recent(), 'relative', 'en')).toMatch(/ago/);
  });
});
