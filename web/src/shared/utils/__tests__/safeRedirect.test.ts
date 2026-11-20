import { postAuthPath, safeRedirectPath } from '../safeRedirect';

const TOKEN = 'dGVzdC10b2tlbi1mb3ItaW52aXRhdGlvbi0xMjM0NTY3OA==';

describe('safeRedirectPath', () => {
  it.each([
    ['a tenant invitation', `/invitations/${TOKEN}`],
    ['a short token', '/invitations/abc'],
    ['url-safe characters', '/invitations/a-b_C9'],
  ])('keeps %s', (_name, value) => {
    expect(safeRedirectPath(value)).toBe(value);
    expect(postAuthPath(value)).toBe(value);
  });

  it.each([
    ['null', null],
    ['undefined', undefined],
    ['empty', ''],
    ['a root path', '/'],
    ['another internal page', '/dashboard'],
    ['an internal page that merely contains the prefix', '/orgs/invitations/abc'],
    ['no token', '/invitations/'],
    ['no token, no slash', '/invitations'],
    ['a sub path', '/invitations/abc/accept'],
    ['a trailing slash', '/invitations/abc/'],
    ['a query string', '/invitations/abc?x=1'],
    ['a fragment', '/invitations/abc#x'],
    ['an absolute http url', 'https://evil.example/invitations/abc'],
    ['a protocol-relative url', '//evil.example/invitations/abc'],
    ['a protocol-relative url, prefix inside', '//invitations/abc'],
    ['a javascript url', 'javascript:alert(1)'],
    ['a data url', 'data:text/html,<script>alert(1)</script>'],
    ['a javascript url hiding the prefix', 'javascript:/invitations/abc'],
    ['a backslash', '/invitations\\abc'],
    ['a leading backslash', '\\invitations\\abc'],
    ['a slash-backslash mix', '/\\evil.example'],
    ['an encoded slash', '/invitations%2Fabc'],
    ['an encoded slash, lower case', '/invitations/%2fevil.example'],
    ['an encoded backslash', '/invitations/%5cevil.example'],
    ['an encoded dot', '/invitations/%2e%2e/dashboard'],
    ['a double-encoded slash', '/invitations/%252fabc'],
    ['an encoded leading slash', '%2Finvitations/abc'],
    ['dot segments', '/invitations/../dashboard'],
    ['a single dot segment', '/invitations/./abc'],
    ['a leading space', ' /invitations/abc'],
    ['a trailing space', '/invitations/abc '],
    ['an inner space', '/invitations/a bc'],
    ['a trailing newline', '/invitations/abc\n'],
    ['a carriage return', '/invitations/abc\r/evil'],
    ['a tab', '/invitations/\tabc'],
    ['a null byte', '/invitations/abc\u0000'],
    ['a unicode line separator', '/invitations/abc '],
    ['a non-ascii letter', '/invitations/abé'],
    ['a full-width slash', '/invitations／abc'],
    ['a too long token', `/invitations/${'a'.repeat(129)}`],
    ['too much padding', '/invitations/abc==='],
    ['padding in the middle', '/invitations/a=bc'],
    ['upper case prefix', '/Invitations/abc'],
  ])('rejects %s', (_name, value) => {
    expect(safeRedirectPath(value)).toBeNull();
    expect(postAuthPath(value)).toBe('/dashboard');
  });
});
