import {
  ApiError,
  AuthSession,
  CreateMeetupInput,
  JoinRequest,
  LoginInput,
  Meetup,
  Message,
  NearbyQuery,
  PublicUser,
  RegisterInput,
  ReportPayload,
  SendMessageInput,
  UpdateProfileInput,
  User,
} from '../types/unalone';

const DEFAULT_BASE_URL = 'http://localhost:8080/api/v1';

/**
 * Configure via EXPO_PUBLIC_API_URL when pointing at the live Go backend.
 * Example: EXPO_PUBLIC_API_URL=http://localhost:8080/api/v1
 *
 * Read `process.env.EXPO_PUBLIC_API_URL` directly so Expo SDK 52 / Metro
 * statically inlines the value at bundle time.
 * (Expo/React Native installs provide the global `process` type; if running
 * tsc without @types/node, add a minimal process env ambient declaration.)
 */
declare const process: { env: Record<string, string | undefined> } | undefined;

const envApiUrl: string | undefined =
  typeof process !== 'undefined' ? process.env.EXPO_PUBLIC_API_URL : undefined;

export const API_BASE_URL: string = envApiUrl || DEFAULT_BASE_URL;

export const USE_MOCK_API: boolean = !envApiUrl;

let accessToken: string | null = null;

export function setAuthToken(token: string | null): void {
  accessToken = token;
}

export function getAuthToken(): string | null {
  return accessToken;
}

export function getWebSocketUrl(): string {
  const wsBase = API_BASE_URL.replace(/^http/i, 'ws').replace(/\/api\/v1\/?$/, '');
  return `${wsBase}/ws`;
}

async function request<T>(
  path: string,
  options: RequestInit = {}
): Promise<T> {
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

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    headers,
  });

  if (!response.ok) {
    let message = 'Something went wrong. Please try again.';
    let code: string | undefined;
    try {
      const body = (await response.json()) as { message?: string; error?: string; code?: string };
      message = body.message || body.error || message;
      code = body.code;
    } catch {
      // Keep default message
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

  return (await response.json()) as T;
}

/**
 * Typed REST API client matching docs/mvp-plan.md §7 (/api/v1).
 * In local preview mode, AppContext handles state updates with mockData.ts;
 * swapping to the live Go backend only requires setting EXPO_PUBLIC_API_URL.
 */
export const apiClient = {
  // Authentication
  register(input: RegisterInput): Promise<AuthSession> {
    return request<AuthSession>('/auth/register', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },
  login(input: LoginInput): Promise<AuthSession> {
    return request<AuthSession>('/auth/login', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },
  refresh(refreshToken: string): Promise<AuthSession> {
    return request<AuthSession>('/auth/refresh', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
  },
  logout(): Promise<void> {
    return request<void>('/auth/logout', { method: 'POST' });
  },

  // Profiles & devices
  getMe(): Promise<User> {
    return request<User>('/users/me');
  },
  updateMe(input: UpdateProfileInput): Promise<User> {
    return request<User>('/users/me', {
      method: 'PATCH',
      body: JSON.stringify(input),
    });
  },
  deleteMe(): Promise<void> {
    return request<void>('/users/me', { method: 'DELETE' });
  },
  getUser(userId: string): Promise<PublicUser> {
    return request<PublicUser>(`/users/${encodeURIComponent(userId)}`);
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
  createMeetup(input: CreateMeetupInput): Promise<Meetup> {
    return request<Meetup>('/meetups', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },
  getNearbyMeetups(query: NearbyQuery = {}): Promise<Meetup[]> {
    const params = new URLSearchParams();
    if (query.area) params.append('area', query.area);
    if (query.lat !== undefined) params.append('lat', String(query.lat));
    if (query.lng !== undefined) params.append('lng', String(query.lng));
    if (query.radius_km !== undefined) params.append('radius_km', String(query.radius_km));
    const qs = params.toString();
    return request<Meetup[]>(`/meetups/nearby${qs ? `?${qs}` : ''}`);
  },
  getMeetupById(meetupId: string): Promise<Meetup> {
    return request<Meetup>(`/meetups/${encodeURIComponent(meetupId)}`);
  },
  updateMeetup(meetupId: string, patch: Partial<CreateMeetupInput>): Promise<Meetup> {
    return request<Meetup>(`/meetups/${encodeURIComponent(meetupId)}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  },
  closeMeetup(meetupId: string): Promise<Meetup> {
    return request<Meetup>(`/meetups/${encodeURIComponent(meetupId)}/close`, {
      method: 'POST',
    });
  },
  confirmMeetup(meetupId: string): Promise<Meetup> {
    return request<Meetup>(`/meetups/${encodeURIComponent(meetupId)}/confirm`, {
      method: 'POST',
    });
  },
  joinMeetup(meetupId: string): Promise<Meetup> {
    return request<Meetup>(`/meetups/${encodeURIComponent(meetupId)}/join`, {
      method: 'POST',
    });
  },
  leaveMeetup(meetupId: string): Promise<void> {
    return request<void>(`/meetups/${encodeURIComponent(meetupId)}/leave`, {
      method: 'POST',
    });
  },

  // Join requests
  getJoinRequests(meetupId: string): Promise<JoinRequest[]> {
    return request<JoinRequest[]>(`/meetups/${encodeURIComponent(meetupId)}/requests`);
  },
  requestToJoin(meetupId: string, message?: string): Promise<JoinRequest> {
    return request<JoinRequest>(`/meetups/${encodeURIComponent(meetupId)}/requests`, {
      method: 'POST',
      body: JSON.stringify({ message }),
    });
  },
  acceptRequest(requestId: string): Promise<JoinRequest> {
    return request<JoinRequest>(`/requests/${encodeURIComponent(requestId)}/accept`, {
      method: 'POST',
    });
  },
  rejectRequest(requestId: string): Promise<JoinRequest> {
    return request<JoinRequest>(`/requests/${encodeURIComponent(requestId)}/reject`, {
      method: 'POST',
    });
  },
  cancelRequest(requestId: string): Promise<void> {
    return request<void>(`/requests/${encodeURIComponent(requestId)}/cancel`, {
      method: 'POST',
    });
  },

  // Chat
  getMessages(meetupId: string): Promise<Message[]> {
    return request<Message[]>(`/meetups/${encodeURIComponent(meetupId)}/messages`);
  },
  sendMessage(meetupId: string, input: SendMessageInput): Promise<Message> {
    return request<Message>(`/meetups/${encodeURIComponent(meetupId)}/messages`, {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  // Safety
  blockUser(userId: string): Promise<void> {
    return request<void>(`/users/${encodeURIComponent(userId)}/block`, {
      method: 'POST',
    });
  },
  unblockUser(userId: string): Promise<void> {
    return request<void>(`/users/${encodeURIComponent(userId)}/block`, {
      method: 'DELETE',
    });
  },
  createReport(payload: ReportPayload): Promise<{ id: string }> {
    return request<{ id: string }>('/reports', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },
};
