import { SetMetadata } from '@nestjs/common';

export const IS_PUBLIC_KEY = 'isPublicRoute';

/**
 * Marks a route as anonymously reachable at the guard level.
 * Business authorization still applies in MediaService (for example a public
 * view-url is only issued for READY + PUBLIC_READ files).
 */
export const Public = () => SetMetadata(IS_PUBLIC_KEY, true);
