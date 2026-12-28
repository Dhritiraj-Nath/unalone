import {
  ApiError,
  AuthSession,
  CreateMeetupInput,
  JoinRequest,
  LoginInput,
  Meetup,
  MembershipStatus,
  Message,
  NearbyQuery,
  PublicUser,
  RegisterInput,
  ReportPayload,
  SendMessageInput,
  StickerId,
  UpdateProfileInput,
  User,
} from '../types/unalone';

const DEFAULT_BASE_URL = 'http://localhost:8080/api/v1';
const DEFAULT_REQUEST_TIMEOUT_MS = 12000;

export const DEFAULT_NEARBY_CENTER = {
  lat: 12.9716,
  lng: 77.5946,
  radius_km: 25,
} as const;

const KNOWN_AREA_COORDS: Record<string, { lat: number; lng: number }> = {
  indiranagar: { lat: 12.9719, lng: 77.6412 },
  koramangala: { lat: 12.9352, lng: 77.6245 },
  jayanagar: { lat: 12.9308, lng: 77.5838 },
  'hsr layout': { lat: 12.9121, lng: 77.6446 },
  hsr: { lat: 12.9121, lng: 77.6446 },
  'mg road': { lat: 12.9756, lng: 77.6066 },
  whitefield: { lat: 12.9698, lng: 77.7499 },
  bengaluru: { lat: 12.9716, lng: 77.5946 },
  bangalore: { lat: 12.9716, lng: 77.5946 },
};

/**
 * Configure via EXPO_PUBLIC_API_URL when pointing at the live Go backend.
 * Example: EXPO_PUBLIC_API_URL=http://localhost:8080/api/v1
 *
 * Read `process.env.EXPO_PUBLIC_API_URL` directly so Expo SDK / Metro
 * statically inlines the value at bundle time.
 */
declare const process: { env: Record<string, string | undefined> } | undefined;

const envApiUrl: string | undefined =
  typeof process !== 'undefined' ? process.env.EXPO_PUBLIC_API_URL : undefined;

export const API_BASE_URL: string = (envApiUrl || DEFAULT_BASE_URL).replace(/\/+$/, '');

export const USE_MOCK_API: boolean = !envApiUrl;

let accessToken: string | null = null;

export function setAuthToken(token: string | null): void {
  accessToken = token;
}

export function getAuthToken(): string | null {
  return accessToken;
}

export function getWebSocketUrl(meetupId?: string, token?: string | null): string {
  const wsBase = API_BASE_URL.replace(/^http/i, 'ws').replace(/\/api\/v1\/?$/, '');
  const params = new URLSearchParams();
  const effectiveToken = token !== undefined ? token : accessToken;
  if (effectiveToken) params.append('token', effectiveToken);
  if (meetupId) params.append('meetup_id', meetupId);
  const qs = params.toString();
  return `${wsBase}/ws${qs ? `?${qs}` : ''}`;
}

export interface BackendGeoPoint {
  type: string; // "Point"
  coordinates: number[]; // [lng, lat]
}

export interface BackendApproxLocation {
  area_label: string;
  point: BackendGeoPoint;
}

export interface BackendExactVenue {
  name: string;
  address: string;
  notes?: string;
  point: BackendGeoPoint;
}

export interface BackendUser {
  id: string;
  email: string;
  display_name: string;
  bio?: string;
  languages?: string[];
  date_of_birth: string;
  role?: string;
  created_at: string;
  updated_at?: string;
}

export interface BackendPublicProfile {
  id: string;
  display_name: string;
  bio?: string;
  languages?: string[];
}

export interface BackendTokenPair {
  access_token: string;
  refresh_token: string;
  token_type?: string;
  expires_in?: number;
}

export interface BackendAuthResult {
  user: BackendUser;
  tokens: BackendTokenPair;
}

export interface BackendMeetupView {
  id: string;
  creator_id: string;
  title: string;
  description: string;
  activity_category: string;
  mode: 'open' | 'approval';
  status: 'active' | 'closed';
  max_capacity: number;
  participant_count: number;
  languages?: string[];
  start_time?: string;
  public_location: BackendApproxLocation;
  exact_venue?: BackendExactVenue;
  last_confirmed_at?: string;
  closed_at?: string;
  created_at: string;
}

export interface BackendJoinRequest {
  id: string;
  meetup_id: string;
  user_id: string;
  message?: string;
  status: JoinRequest['status'];
  created_at: string;
  updated_at?: string;
}

export interface BackendMessage {
  id: string;
  meetup_id: string;
  sender_id: string;
  type: 'text' | 'sticker';
  body?: string;
  sticker_id?: string;
  created_at: string;
}

export interface BackendBlock {
  id: string;
  blocker_id: string;
  blocked_id: string;
  created_at: string;
}

export interface BackendReport {
  id: string;
  status?: string;
}

export interface BackendCreateMeetupPayload {
  title: string;
  description: string;
  activity_category: string;
  mode: 'open' | 'approval';
  max_capacity: number;
  languages?: string[];
  start_time?: string;
  area_label: string;
  exact_venue: BackendExactVenue;
}

export interface BackendAcceptResult {
  request: BackendJoinRequest;
  meetup: BackendMeetupView;
  participant: {
    id: string;
    meetup_id: string;
    user_id: string;
    role: string;
    joined_at: string;
  };
}

export function getInitialsFromName(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return 'U';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
}

export function mapBackendUser(u: BackendUser): User {
  return {
    id: u.id,
    email: u.email,
    display_name: u.display_name,
    bio: u.bio ?? '',
    languages: u.languages && u.languages.length > 0 ? u.languages : ['English'],
    initials: getInitialsFromName(u.display_name),
    date_of_birth: u.date_of_birth,
    created_at: u.created_at,
    has_completed_first_meetup: false,
  };
}

export function mapBackendPublicUser(u: BackendPublicProfile): PublicUser {
  return {
    id: u.id,
    display_name: u.display_name,
    bio: u.bio ?? '',
    languages: u.languages && u.languages.length > 0 ? u.languages : ['English'],
    initials: getInitialsFromName(u.display_name),
  };
}

export function coordsForArea(areaLabel: string): { lat: number; lng: number } {
  const normalized = areaLabel.trim().toLowerCase();
  for (const [key, coords] of Object.entries(KNOWN_AREA_COORDS)) {
    if (normalized.includes(key)) {
      return coords;
    }
  }
  return {
    lat: DEFAULT_NEARBY_CENTER.lat,
    lng: DEFAULT_NEARBY_CENTER.lng,
  };
}

function projectToMapXY(lat: number, lng: number): { map_x: number; map_y: number } {
  // Deterministic projection centered around Bengaluru for placeholder map canvas.
  const minLng = 77.50;
  const maxLng = 77.76;
  const minLat = 12.86;
  const maxLat = 13.06;
  const rawX = (lng - minLng) / (maxLng - minLng);
  const rawY = 1 - (lat - minLat) / (maxLat - minLat);
  const clamp = (v: number) => Math.max(0.14, Math.min(0.86, v));
  return {
    map_x: Number.isFinite(rawX) ? clamp(rawX) : 0.5,
    map_y: Number.isFinite(rawY) ? clamp(rawY) : 0.5,
  };
}

function toOptionalIsoStartTime(raw?: string): string | undefined {
  const trimmed = raw?.trim();
  if (!trimmed) return undefined;
  const parsed = Date.parse(trimmed);
  if (Number.isNaN(parsed)) return undefined;
  return new Date(parsed).toISOString();
}

export function buildCreateMeetupPayload(input: CreateMeetupInput): BackendCreateMeetupPayload {
  const approxCoords = coordsForArea(input.approximate_area);
  const startTimeIso = toOptionalIsoStartTime(input.start_time);

  const payload: BackendCreateMeetupPayload = {
    title: input.title.trim(),
    description: input.description.trim(),
    activity_category: input.activity_category.trim(),
    mode: input.mode,
    max_capacity: input.max_capacity,
    languages: input.languages && input.languages.length > 0 ? input.languages : ['English'],
    area_label: input.approximate_area.trim(),
    exact_venue: {
      name: input.exact_venue.name.trim(),
      address: input.exact_venue.address.trim(),
      notes: input.exact_venue.note?.trim() || undefined,
      point: {
        type: 'Point',
        coordinates: [approxCoords.lng, approxCoords.lat],
      },
    },
  };

  if (startTimeIso) {
    payload.start_time = startTimeIso;
  }

  return payload;
}

export function mapMeetupViewToMeetup(
  view: BackendMeetupView,
  opts: {
    currentUser: User | null;
    existing?: Meetup;
    creatorProfile?: PublicUser;
    uiIdOverride?: string;
  }
): Meetup {
  const { currentUser, existing, creatorProfile, uiIdOverride } = opts;
  const coords = view.public_location?.point?.coordinates;
  const approxLng =
    Array.isArray(coords) && typeof coords[0] === 'number'
      ? coords[0]
      : DEFAULT_NEARBY_CENTER.lng;
  const approxLat =
    Array.isArray(coords) && typeof coords[1] === 'number'
      ? coords[1]
      : DEFAULT_NEARBY_CENTER.lat;

  const isCreator = currentUser !== null && view.creator_id === currentUser.id;
  const serverReturnedExactVenue = Boolean(view.exact_venue);

  let membershipStatus: MembershipStatus = 'none';
  if (isCreator) {
    membershipStatus = 'creator';
  } else if (serverReturnedExactVenue) {
    membershipStatus = 'joined';
  } else if (
    existing?.membership_status === 'pending' ||
    existing?.membership_status === 'rejected'
  ) {
    membershipStatus = existing.membership_status;
  }

  const publicMe: PublicUser | null = currentUser
    ? {
        id: currentUser.id,
        display_name: currentUser.display_name,
        bio: currentUser.bio,
        languages: currentUser.languages,
        initials: currentUser.initials,
      }
    : null;

  const resolvedCreator: PublicUser =
    creatorProfile ??
    (isCreator && publicMe
      ? publicMe
      : existing?.creator.id === view.creator_id
        ? existing.creator
        : {
            id: view.creator_id,
            display_name: 'Host',
            bio: '',
            languages: view.languages && view.languages.length > 0 ? view.languages : ['English'],
            initials: 'HO',
          });

  const existingParticipants = existing?.participants ?? [];
  const nextParticipants = existingParticipants.length > 0 ? [...existingParticipants] : [resolvedCreator];
  if (publicMe && (membershipStatus === 'creator' || membershipStatus === 'joined')) {
    if (!nextParticipants.some((p) => p.id === publicMe.id)) {
      nextParticipants.push(publicMe);
    }
  }

  const { map_x, map_y } = projectToMapXY(approxLat, approxLng);
  const lastConfirmedMs = view.last_confirmed_at ? Date.parse(view.last_confirmed_at) : NaN;
  const needsReconfirmation =
    view.status === 'active' &&
    isCreator &&
    !Number.isNaN(lastConfirmedMs) &&
    Date.now() - lastConfirmedMs > 72 * 60 * 60 * 1000;

  return {
    id: uiIdOverride ?? view.id,
    creator_id: view.creator_id,
    creator: resolvedCreator,
    title: view.title,
    description: view.description,
    activity_category: view.activity_category,
    mode: view.mode,
    status: view.status,
    max_capacity: view.max_capacity,
    participant_count: view.participant_count,
    languages: view.languages && view.languages.length > 0 ? view.languages : ['English'],
    approximate_area: view.public_location?.area_label || 'Nearby area',
    approx_lat: approxLat,
    approx_lng: approxLng,
    // Strictly preserve exact_venue ONLY when returned by the server for authorized members.
    exact_venue: view.exact_venue
      ? {
          name: view.exact_venue.name,
          address: view.exact_venue.address,
          note: view.exact_venue.notes || undefined,
        }
      : undefined,
    map_x,
    map_y,
    start_time: view.start_time,
    created_at: view.created_at,
    updated_at: view.closed_at || view.last_confirmed_at || view.created_at,
    closed_at: view.closed_at,
    needs_reconfirmation: needsReconfirmation,
    membership_status: membershipStatus,
    pending_request_id: membershipStatus === 'pending' ? existing?.pending_request_id : undefined,
    participants: nextParticipants,
  };
}

export function mapBackendJoinRequest(
  req: BackendJoinRequest,
  opts: { requesterProfile?: PublicUser; uiMeetupIdOverride?: string }
): JoinRequest {
  const requester: PublicUser = opts.requesterProfile ?? {
    id: req.user_id,
    display_name: 'Neighbor',
    bio: '',
    languages: ['English'],
    initials: 'NE',
  };
  return {
    id: req.id,
    meetup_id: opts.uiMeetupIdOverride ?? req.meetup_id,
    user_id: req.user_id,
    requester,
    message: req.message,
    status: req.status,
    created_at: req.created_at,
  };
}

export function mapBackendMessage(
  msg: BackendMessage,
  opts: { senderName: string; uiMeetupIdOverride?: string }
): Message {
  return {
    id: msg.id,
    meetup_id: opts.uiMeetupIdOverride ?? msg.meetup_id,
    sender_id: msg.sender_id,
    sender_name: opts.senderName,
    type: msg.type,
    text: msg.type === 'text' ? msg.body ?? '' : undefined,
    sticker_id: msg.type === 'sticker' ? (msg.sticker_id as StickerId | undefined) : undefined,
    created_at: msg.created_at,
    send_status: 'sent',
  };
}

export function isApiError(value: unknown): value is ApiError {
  return (
    typeof value === 'object' &&
    value !== null &&
    'status' in value &&
    'message' in value &&
    typeof (value as ApiError).message === 'string'
  );
}

export function getFriendlyErrorMessage(
  error: unknown,
  fallback = 'Could not reach the server right now. Please try again.'
): string {
  if (isApiError(error)) {
    return error.message || fallback;
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  if (USE_MOCK_API) {
    throw {
      status: 0,
      code: 'MOCK_MODE',
      message: 'Running in local mock mode. Set EXPO_PUBLIC_API_URL to use the Go backend.',
    } satisfies ApiError;
  }

  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string> | undefined),
  };

  if (accessToken) {
    headers.Authorization = `Bearer ${accessToken}`;
  }

  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), DEFAULT_REQUEST_TIMEOUT_MS);

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      ...options,
      headers,
      signal: options.signal ?? controller.signal,
    });
  } catch (err) {
    const isAbort =
      typeof err === 'object' && err !== null && (err as { name?: string }).name === 'AbortError';
    throw {
      status: 0,
      code: isAbort ? 'TIMEOUT' : 'NETWORK_ERROR',
      message: isAbort
        ? 'The server took too long to respond. Please check your connection and try again.'
        : 'Could not reach the Unalone server. Please check your connection and try again.',
    } satisfies ApiError;
  } finally {
    clearTimeout(timeoutId);
  }

  if (!response.ok) {
    let message = 'Something went wrong. Please try again.';
    let code: string | undefined;
    try {
      const body = (await response.json()) as {
        message?: string;
        error?: string;
        code?: string;
      };
      message = body.message || body.error || message;
      code = body.code;
    } catch {
      // Keep default message when error body is not JSON.
    }
    throw {
      status: response.status,
      message,
      code,
    } satisfies ApiError;
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  if (!text) {
    return undefined as T;
  }
  return JSON.parse(text) as T;
}

/**
 * Typed REST API client matching the live Go backend (/api/v1).
 * Mock mode stays active whenever EXPO_PUBLIC_API_URL is unset.
 */
export const apiClient = {
  // Authentication
  async register(input: RegisterInput): Promise<AuthSession> {
    const res = await request<BackendAuthResult>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({
        email: input.email.trim(),
        password: input.password,
        display_name: input.display_name.trim(),
        date_of_birth: input.date_of_birth.trim(),
        bio: input.bio?.trim() || undefined,
        languages: input.languages,
      }),
    });
    return {
      access_token: res.tokens.access_token,
      refresh_token: res.tokens.refresh_token,
      user: mapBackendUser(res.user),
    };
  },

  async login(input: LoginInput): Promise<AuthSession> {
    const res = await request<BackendAuthResult>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({
        email: input.email.trim(),
        password: input.password,
      }),
    });
    return {
      access_token: res.tokens.access_token,
      refresh_token: res.tokens.refresh_token,
      user: mapBackendUser(res.user),
    };
  },

  refresh(refreshToken: string): Promise<BackendTokenPair> {
    return request<BackendTokenPair>('/auth/refresh', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
  },

  logout(refreshToken?: string): Promise<void> {
    return request<void>('/auth/logout', {
      method: 'POST',
      body: refreshToken ? JSON.stringify({ refresh_token: refreshToken }) : undefined,
    });
  },

  // Profiles & devices
  async getMe(): Promise<User> {
    const res = await request<BackendUser>('/users/me');
    return mapBackendUser(res);
  },

  async updateMe(input: UpdateProfileInput): Promise<User> {
    const res = await request<BackendUser>('/users/me', {
      method: 'PATCH',
      body: JSON.stringify({
        display_name: input.display_name.trim(),
        bio: input.bio.trim(),
        languages: input.languages,
      }),
    });
    return mapBackendUser(res);
  },

  deleteMe(): Promise<void> {
    return request<void>('/users/me', { method: 'DELETE' });
  },

  async getUser(userId: string): Promise<PublicUser> {
    const res = await request<BackendPublicProfile>(`/users/${encodeURIComponent(userId)}`);
    return mapBackendPublicUser(res);
  },

  registerDevice(token: string, platform: 'ios' | 'android' | 'web'): Promise<{ id: string }> {
    return request<{ id: string }>('/devices', {
      method: 'POST',
      body: JSON.stringify({ token, platform }),
    });
  },

  deleteDevice(deviceId: string): Promise<void> {
    return request<void>(`/devices/${encodeURIComponent(deviceId)}`, {
      method: 'DELETE',
    });
  },

  // Meetups
  createMeetup(input: CreateMeetupInput): Promise<BackendMeetupView> {
    return request<BackendMeetupView>('/meetups', {
      method: 'POST',
      body: JSON.stringify(buildCreateMeetupPayload(input)),
    });
  },

  async getNearbyMeetups(query: NearbyQuery = {}): Promise<BackendMeetupView[]> {
    const params = new URLSearchParams();
    const lat = query.lat ?? DEFAULT_NEARBY_CENTER.lat;
    const lng = query.lng ?? DEFAULT_NEARBY_CENTER.lng;
    const radiusKm = query.radius_km ?? DEFAULT_NEARBY_CENTER.radius_km;
    params.append('lat', String(lat));
    params.append('lng', String(lng));
    params.append('radius_km', String(radiusKm));
    const res = await request<{ meetups?: BackendMeetupView[] }>(
      `/meetups/nearby?${params.toString()}`
    );
    return Array.isArray(res?.meetups) ? res.meetups : [];
  },

  getMeetupById(meetupId: string): Promise<BackendMeetupView> {
    return request<BackendMeetupView>(`/meetups/${encodeURIComponent(meetupId)}`);
  },

  updateMeetup(
    meetupId: string,
    patch: Partial<BackendCreateMeetupPayload>
  ): Promise<BackendMeetupView> {
    return request<BackendMeetupView>(`/meetups/${encodeURIComponent(meetupId)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },

  closeMeetup(meetupId: string): Promise<BackendMeetupView> {
    return request<BackendMeetupView>(`/meetups/${encodeURIComponent(meetupId)}/close`, {
      method: 'POST',
    });
  },

  confirmMeetup(meetupId: string): Promise<BackendMeetupView> {
    return request<BackendMeetupView>(`/meetups/${encodeURIComponent(meetupId)}/confirm`, {
      method: 'POST',
    });
  },

  async joinMeetup(meetupId: string): Promise<BackendMeetupView> {
    const res = await request<{ meetup: BackendMeetupView }>(
      `/meetups/${encodeURIComponent(meetupId)}/join`,
      { method: 'POST' }
    );
    return res.meetup;
  },

  async leaveMeetup(meetupId: string): Promise<BackendMeetupView> {
    const res = await request<{ meetup: BackendMeetupView }>(
      `/meetups/${encodeURIComponent(meetupId)}/leave`,
      { method: 'POST' }
    );
    return res.meetup;
  },

  // Join requests
  async getJoinRequests(meetupId: string): Promise<BackendJoinRequest[]> {
    const res = await request<{ requests?: BackendJoinRequest[] }>(
      `/meetups/${encodeURIComponent(meetupId)}/requests`
    );
    return Array.isArray(res?.requests) ? res.requests : [];
  },

  requestToJoin(meetupId: string, message?: string): Promise<BackendJoinRequest> {
    return request<BackendJoinRequest>(`/meetups/${encodeURIComponent(meetupId)}/requests`, {
      method: 'POST',
      body: JSON.stringify({ message: message?.trim() || undefined }),
    });
  },

  acceptRequest(requestId: string): Promise<BackendAcceptResult> {
    return request<BackendAcceptResult>(`/requests/${encodeURIComponent(requestId)}/accept`, {
      method: 'POST',
    });
  },

  rejectRequest(requestId: string): Promise<BackendJoinRequest> {
    return request<BackendJoinRequest>(`/requests/${encodeURIComponent(requestId)}/reject`, {
      method: 'POST',
    });
  },

  cancelRequest(requestId: string): Promise<BackendJoinRequest> {
    return request<BackendJoinRequest>(`/requests/${encodeURIComponent(requestId)}/cancel`, {
      method: 'POST',
    });
  },

  // Chat
  async getMessages(
    meetupId: string,
    opts?: { since?: string; limit?: number }
  ): Promise<BackendMessage[]> {
    const params = new URLSearchParams();
    if (opts?.since) params.append('since', opts.since);
    if (opts?.limit !== undefined) params.append('limit', String(opts.limit));
    const qs = params.toString();
    const res = await request<{ meetup_id: string; messages?: BackendMessage[] }>(
      `/meetups/${encodeURIComponent(meetupId)}/messages${qs ? `?${qs}` : ''}`
    );
    return Array.isArray(res?.messages) ? res.messages : [];
  },

  sendMessage(meetupId: string, input: SendMessageInput): Promise<BackendMessage> {
    const body =
      input.type === 'text'
        ? { type: 'text', body: input.text?.trim() ?? '' }
        : { type: 'sticker', sticker_id: input.sticker_id };
    return request<BackendMessage>(`/meetups/${encodeURIComponent(meetupId)}/messages`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },

  // Safety
  blockUser(userId: string): Promise<BackendBlock> {
    return request<BackendBlock>(`/users/${encodeURIComponent(userId)}/block`, {
      method: 'POST',
    });
  },

  unblockUser(userId: string): Promise<void> {
    return request<void>(`/users/${encodeURIComponent(userId)}/block`, {
      method: 'DELETE',
    });
  },

  createReport(payload: ReportPayload): Promise<BackendReport> {
    // Go safety handler uses DisallowUnknownFields() — send only accepted fields.
    return request<BackendReport>('/reports', {
      method: 'POST',
      body: JSON.stringify({
        target_type: payload.target_type,
        target_id: payload.target_id,
        reason: payload.reason,
        details: payload.details?.trim() || undefined,
      }),
    });
  },
};
