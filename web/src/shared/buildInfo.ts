import type { WebBuildInfo } from '../domain/entities/SystemInfo';

export const WEB_BUILD: WebBuildInfo = {
  version: __APP_VERSION__,
  commit: __APP_COMMIT__,
  buildDate: __APP_BUILD_DATE__,
};
