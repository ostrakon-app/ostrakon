import type { ParsedEndpoint } from './openApiParser';

/**
 * curl example of an endpoint: full URL on the instance origin, and the credential
 * header named by the operation's security definition (never a real secret).
 */
export const buildCurlExample = (endpoint: ParsedEndpoint, origin: string): string => {
  let curl = `curl -X ${endpoint.method.toUpperCase()} "${origin}${endpoint.fullPath}"`;

  if (endpoint.authHeader) {
    const value = endpoint.authHeader === 'Authorization' ? 'Bearer YOUR_ACCESS_TOKEN' : 'YOUR_API_KEY';
    curl += ` \\\n  -H "${endpoint.authHeader}: ${value}"`;
  }

  if (endpoint.requestBody) {
    curl += ` \\\n  -H "Content-Type: application/json"`;
    curl += ` \\\n  -d '{}'`;
  }

  return curl;
};
