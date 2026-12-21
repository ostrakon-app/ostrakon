import type { Edition } from './SystemInfo';

// Instance switches reported by GET /system/features - aligned with the API
// contract. Readable without a session, unlike SystemInfo.
export interface SystemFeatures {
  edition: Edition;
  // false: /public/* is not served and a trigger cannot be made public
  publicTriggers: boolean;
  // false: POST /auth/register creates no account
  signup: boolean;
}
