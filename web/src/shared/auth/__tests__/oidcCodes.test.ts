import {
  LOGIN_ERROR_CODES,
  SETTINGS_ERROR_CODES,
  classifyOidcActionError,
  toMessageKey,
} from '../oidcCodes';

describe('toMessageKey', () => {
  it.each(LOGIN_ERROR_CODES)('maps the login code %s to its own key', (code) => {
    expect(toMessageKey(code, LOGIN_ERROR_CODES)).toBe(`auth.oidc.errors.${code}`);
  });

  it.each(SETTINGS_ERROR_CODES)('maps the settings code %s to its own key', (code) => {
    expect(toMessageKey(code, SETTINGS_ERROR_CODES)).toBe(`auth.oidc.errors.${code}`);
  });

  it.each([null, '', '<script>', 'oidc_unknown', '__proto__', 'auth.oidc.errors.oidc_failed'])(
    'falls back to the generic key for %j',
    (code) => {
      expect(toMessageKey(code, LOGIN_ERROR_CODES)).toBe('auth.oidc.errors.generic');
    },
  );

  it('only accepts the codes of the page that asks', () => {
    expect(toMessageKey('oidc_already_linked', LOGIN_ERROR_CODES)).toBe('auth.oidc.errors.generic');
    expect(toMessageKey('registration_conflict', SETTINGS_ERROR_CODES)).toBe(
      'auth.oidc.errors.generic',
    );
  });
});

describe('classifyOidcActionError', () => {
  const err = (status: number, error: string) => ({ status, data: { error } });

  it.each([
    [err(403, 'invalid_credentials'), 'invalid_credentials'],
    [err(403, 'stepup_required'), 'stepup_required'],
    [err(409, 'last_login_method'), 'last_login_method'],
    [err(503, 'service_unavailable'), 'unavailable'],
    [err(502, 'provider_unavailable'), 'unavailable'],
    [err(404, 'identity_not_found'), 'failed'],
    [err(401, 'invalid_credentials'), 'failed'],
    [new TypeError('Failed to fetch'), 'failed'],
    [null, 'failed'],
  ])('classifies %j as %s', (error, expected) => {
    expect(classifyOidcActionError(error)).toBe(expected);
  });
});
