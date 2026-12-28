import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { Alert } from 'react-native';
import {
  CURRENT_USER,
  INITIAL_BLOCKED_USERS,
  INITIAL_JOIN_REQUESTS,
  INITIAL_MEETUPS,
  INITIAL_MESSAGES,
} from '../data/mockData';
import {
  apiClient,
  coordsForArea,
  DEFAULT_NEARBY_CENTER,
  getAuthToken,
  getFriendlyErrorMessage,
  getInitialsFromName,
  getWebSocketUrl,
  isApiError,
  mapBackendJoinRequest,
  mapBackendMessage,
  mapMeetupViewToMeetup,
  setAuthToken,
  USE_MOCK_API,
} from '../services/api';
import { ColorSchemeName } from '../theme/tokens';
import {
  BlockedUser,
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
  StickerId,
  UpdateProfileInput,
  User,
} from '../types/unalone';

interface PreviewFlags {
  isOffline: boolean;
  locationDeclined: boolean;
  isLoadingMeetups: boolean;
  forceEmptyNearby: boolean;
  themeOverride?: ColorSchemeName;
}

interface AppContextValue {
  isAuthenticated: boolean;
  user: User | null;
  meetups: Meetup[];
  joinRequests: Record<string, JoinRequest[]>;
  messages: Record<string, Message[]>;
  blockedUsers: BlockedUser[];
  reportsCount: number;
  safetyTipDismissed: boolean;
  firstJoinBannerMeetupId: string | null;
  acceptedBannerMeetupId: string | null;
  preview: PreviewFlags;
  apiError: string | null;
  isSyncing: boolean;

  // Auth
  signIn: (input: LoginInput) => { ok: boolean; error?: string };
  signUp: (input: RegisterInput) => { ok: boolean; error?: string };
  logOut: () => void;
  deleteAccount: () => void;

  // Profile
  updateProfile: (input: UpdateProfileInput) => void;
  dismissSafetyTip: () => void;
  clearFirstJoinBanner: () => void;
  clearAcceptedBanner: () => void;
  clearApiError: () => void;

  // Meetups
  refreshNearbyMeetups: (query?: NearbyQuery) => Promise<Meetup[]>;
  createMeetup: (input: CreateMeetupInput) => Meetup;
  joinMeetup: (meetupId: string) => { ok: boolean; error?: string };
  requestToJoin: (meetupId: string, note?: string) => { ok: boolean; error?: string };
  cancelJoinRequest: (meetupId: string) => void;
  closeMeetup: (meetupId: string) => void;
  confirmMeetup: (meetupId: string) => void;
  leaveMeetup: (meetupId: string) => { closedMeetup: boolean };

  // Creator join requests
  acceptRequest: (meetupId: string, requestId: string) => { ok: boolean; error?: string };
  rejectRequest: (meetupId: string, requestId: string) => void;

  // Chat
  loadMessages: (meetupId: string) => Promise<Message[]>;
  sendMessage: (meetupId: string, input: SendMessageInput) => Promise<Message | null>;
  sendTextMessage: (meetupId: string, text: string) => void;
  sendStickerMessage: (meetupId: string, stickerId: StickerId) => void;
  retryMessage: (meetupId: string, messageId: string) => void;

  // Safety
  blockUser: (target: PublicUser) => void;
  unblockUser: (userId: string) => void;
  submitReport: (payload: ReportPayload) => void;
  isUserBlocked: (userId: string) => boolean;

  // Local QA preview toggles
  setPreviewFlag: <K extends keyof PreviewFlags>(key: K, value: PreviewFlags[K]) => void;
  resetSafetyTip: () => void;
  triggerLocationRetry: () => void;
}

const AppContext = createContext<AppContextValue | undefined>(undefined);

export function isAtLeast18(dobIso: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(dobIso.trim());
  if (!match) return false;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const dob = new Date(year, month - 1, day);
  if (
    dob.getFullYear() !== year ||
    dob.getMonth() !== month - 1 ||
    dob.getDate() !== day
  ) {
    return false;
  }
  const today = new Date();
  let age = today.getFullYear() - year;
  const hasHadBirthday =
    today.getMonth() > month - 1 ||
    (today.getMonth() === month - 1 && today.getDate() >= day);
  if (!hasHadBirthday) {
    age -= 1;
  }
  return age >= 18;
}

function toPublicUser(u: User): PublicUser {
  return {
    id: u.id,
    display_name: u.display_name,
    bio: u.bio,
    languages: u.languages,
    initials: u.initials,
  };
}

export function AppProvider({ children }: { children: React.ReactNode }) {
  // Mock mode starts signed in for immediate offline/demo preview.
  // Live mode (EXPO_PUBLIC_API_URL set) starts signed out for real backend auth.
  const [user, setUser] = useState<User | null>(USE_MOCK_API ? CURRENT_USER : null);
  const [meetups, setMeetups] = useState<Meetup[]>(USE_MOCK_API ? INITIAL_MEETUPS : []);
  const [joinRequests, setJoinRequests] = useState<Record<string, JoinRequest[]>>(
    USE_MOCK_API ? INITIAL_JOIN_REQUESTS : {}
  );
  const [messages, setMessages] = useState<Record<string, Message[]>>(
    USE_MOCK_API ? INITIAL_MESSAGES : {}
  );
  const [blockedUsers, setBlockedUsers] = useState<BlockedUser[]>(
    USE_MOCK_API ? INITIAL_BLOCKED_USERS : []
  );
  const [reportsCount, setReportsCount] = useState(0);
  const [safetyTipDismissed, setSafetyTipDismissed] = useState(false);
  const [firstJoinBannerMeetupId, setFirstJoinBannerMeetupId] = useState<string | null>(null);
  const [acceptedBannerMeetupId, setAcceptedBannerMeetupId] = useState<string | null>(null);
  const [hasTriggeredFirstJoin, setHasTriggeredFirstJoin] = useState(false);
  const [apiError, setApiError] = useState<string | null>(null);
  const [isSyncing, setIsSyncing] = useState(false);

  const [preview, setPreview] = useState<PreviewFlags>({
    isOffline: false,
    locationDeclined: false,
    isLoadingMeetups: false,
    forceEmptyNearby: false,
    themeOverride: undefined,
  });

  // Live session & reconciliation refs (avoid stale closures and keep UI IDs stable).
  const userRef = useRef<User | null>(user);
  const meetupsRef = useRef<Meetup[]>(meetups);
  const joinRequestsRef = useRef<Record<string, JoinRequest[]>>(joinRequests);
  const messagesRef = useRef<Record<string, Message[]>>(messages);
  const refreshTokenRef = useRef<string | null>(null);
  const userCacheRef = useRef<Map<string, PublicUser>>(new Map());
  const serverMeetupIdRef = useRef<Map<string, string>>(new Map());
  const uiMeetupIdRef = useRef<Map<string, string>>(new Map());
  const pendingMeetupCreateRef = useRef<Map<string, Promise<string | null>>>(new Map());
  const serverRequestIdRef = useRef<Map<string, string>>(new Map());
  const wsRef = useRef<{ meetupId: string; socket: WebSocket } | null>(null);

  useEffect(() => {
    userRef.current = user;
    if (user) {
      userCacheRef.current.set(user.id, toPublicUser(user));
    }
  }, [user]);

  useEffect(() => {
    meetupsRef.current = meetups;
  }, [meetups]);

  useEffect(() => {
    joinRequestsRef.current = joinRequests;
  }, [joinRequests]);

  useEffect(() => {
    messagesRef.current = messages;
  }, [messages]);

  const closeSocket = useCallback(() => {
    if (wsRef.current) {
      try {
        wsRef.current.socket.close();
      } catch {
        // Ignore close errors.
      }
      wsRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => {
      closeSocket();
    };
  }, [closeSocket]);

  const reportError = useCallback((title: string, error: unknown, fallback?: string) => {
    const msg = getFriendlyErrorMessage(error, fallback);
    setApiError(msg);
    Alert.alert(title, msg);
    return msg;
  }, []);

  const clearApiError = useCallback(() => {
    setApiError(null);
  }, []);

  const resetLiveState = useCallback(() => {
    closeSocket();
    setAuthToken(null);
    refreshTokenRef.current = null;
    serverMeetupIdRef.current.clear();
    uiMeetupIdRef.current.clear();
    pendingMeetupCreateRef.current.clear();
    serverRequestIdRef.current.clear();
    userCacheRef.current.clear();
    setMeetups([]);
    setJoinRequests({});
    setMessages({});
    setBlockedUsers([]);
    setFirstJoinBannerMeetupId(null);
    setAcceptedBannerMeetupId(null);
    setSafetyTipDismissed(false);
    setHasTriggeredFirstJoin(false);
    setApiError(null);
    setUser(null);
  }, [closeSocket]);

  const resolvePublicUser = useCallback(async (userId: string): Promise<PublicUser | undefined> => {
    const cached = userCacheRef.current.get(userId);
    if (cached) return cached;
    if (USE_MOCK_API) return undefined;
    try {
      const profile = await apiClient.getUser(userId);
      userCacheRef.current.set(userId, profile);
      return profile;
    } catch {
      return undefined;
    }
  }, []);

  const resolveServerMeetupId = useCallback(async (uiMeetupId: string): Promise<string> => {
    const mapped = serverMeetupIdRef.current.get(uiMeetupId);
    if (mapped) return mapped;
    const pending = pendingMeetupCreateRef.current.get(uiMeetupId);
    if (pending) {
      const resolved = await pending;
      if (resolved) return resolved;
    }
    return uiMeetupId;
  }, []);

  const isUserBlocked = useCallback(
    (userId: string) => blockedUsers.some((entry) => entry.user.id === userId),
    [blockedUsers]
  );

  const loadJoinRequestsForMeetup = useCallback(
    async (uiMeetupId: string): Promise<JoinRequest[]> => {
      if (USE_MOCK_API) {
        return joinRequestsRef.current[uiMeetupId] ?? [];
      }
      if (!getAuthToken()) return [];
      try {
        const serverId = await resolveServerMeetupId(uiMeetupId);
        const backendReqs = await apiClient.getJoinRequests(serverId);
        const hydrated = await Promise.all(
          backendReqs.map(async (req) => {
            const requesterProfile = await resolvePublicUser(req.user_id);
            return mapBackendJoinRequest(req, {
              requesterProfile,
              uiMeetupIdOverride: uiMeetupId,
            });
          })
        );
        setJoinRequests((prev) => ({
          ...prev,
          [uiMeetupId]: hydrated,
        }));
        return hydrated;
      } catch (err) {
        setApiError(
          getFriendlyErrorMessage(err, 'Could not load join requests right now.')
        );
        return joinRequestsRef.current[uiMeetupId] ?? [];
      }
    },
    [resolvePublicUser, resolveServerMeetupId]
  );

  const refreshNearbyMeetups = useCallback(
    async (query: NearbyQuery = {}): Promise<Meetup[]> => {
      if (USE_MOCK_API) {
        return meetupsRef.current;
      }
      if (!getAuthToken()) {
        return [];
      }

      setIsSyncing(true);
      try {
        const views = await apiClient.getNearbyMeetups({
          lat: query.lat ?? DEFAULT_NEARBY_CENTER.lat,
          lng: query.lng ?? DEFAULT_NEARBY_CENTER.lng,
          radius_km: query.radius_km ?? DEFAULT_NEARBY_CENTER.radius_km,
        });
        setApiError(null);

        const activeUser = userRef.current;
        const existingByServerId = new Map<string, Meetup>();
        for (const m of meetupsRef.current) {
          const sid = serverMeetupIdRef.current.get(m.id) ?? m.id;
          existingByServerId.set(sid, m);
        }

        const creatorIds = Array.from(new Set(views.map((v) => v.creator_id)));
        await Promise.all(
          creatorIds.map(async (cid) => {
            if (!userCacheRef.current.has(cid)) {
              await resolvePublicUser(cid);
            }
          })
        );

        const mapped = views.map((view) => {
          const existing = existingByServerId.get(view.id);
          const uiIdOverride = uiMeetupIdRef.current.get(view.id) ?? existing?.id ?? view.id;
          const creatorProfile = userCacheRef.current.get(view.creator_id);

          const base = mapMeetupViewToMeetup(view, {
            currentUser: activeUser,
            existing,
            creatorProfile,
            uiIdOverride,
          });

          // Preserve server-granted exact_venue ONLY if user is already an authorized member.
          const isKnownMember =
            existing?.membership_status === 'creator' ||
            existing?.membership_status === 'joined';
          if (isKnownMember && existing?.exact_venue && !base.exact_venue) {
            return {
              ...base,
              membership_status: existing.membership_status,
              exact_venue: existing.exact_venue,
            };
          }
          return base;
        });

        const returnedServerIds = new Set(views.map((v) => v.id));
        const retained = meetupsRef.current.filter((m) => {
          const sid = serverMeetupIdRef.current.get(m.id) ?? m.id;
          if (returnedServerIds.has(sid)) return false;
          // Retain user's own hosted/joined/pending/closed meetups even if outside nearby radius.
          return m.membership_status !== 'none' || m.id.startsWith('temp_mtp_');
        });

        const merged = [...mapped, ...retained];
        setMeetups(merged);

        // Best-effort refresh of pending requests for hosted active meetups.
        const hostedIds = merged
          .filter((m) => m.membership_status === 'creator' && m.status === 'active' && !m.id.startsWith('temp_mtp_'))
          .map((m) => m.id);
        for (const hostedId of hostedIds) {
          void loadJoinRequestsForMeetup(hostedId);
        }

        return merged;
      } catch (err) {
        const msg = getFriendlyErrorMessage(
          err,
          'Could not reach the Unalone server. Showing your last loaded meetups.'
        );
        setApiError(msg);
        return meetupsRef.current;
      } finally {
        setIsSyncing(false);
      }
    },
    [loadJoinRequestsForMeetup, resolvePublicUser]
  );

  // Trigger initial nearby discovery whenever a live user session becomes active.
  useEffect(() => {
    if (!USE_MOCK_API && user && getAuthToken()) {
      void refreshNearbyMeetups();
    }
  }, [user?.id, refreshNearbyMeetups]);

  const signIn = useCallback(
    (input: LoginInput) => {
      const trimmedEmail = input.email.trim();
      if (!trimmedEmail || !trimmedEmail.includes('@')) {
        return { ok: false, error: 'Please enter a valid email address.' };
      }
      if (input.password.trim().length < 6) {
        return { ok: false, error: 'Password must be at least 6 characters.' };
      }

      if (USE_MOCK_API) {
        setUser((prev) => ({
          ...(prev ?? CURRENT_USER),
          email: trimmedEmail,
        }));
        return { ok: true };
      }

      setApiError(null);
      setIsSyncing(true);
      void (async () => {
        try {
          const session = await apiClient.login({
            email: trimmedEmail,
            password: input.password,
          });
          setAuthToken(session.access_token);
          refreshTokenRef.current = session.refresh_token;
          userCacheRef.current.set(session.user.id, toPublicUser(session.user));
          setUser(session.user);
        } catch (err) {
          reportError('Could not log in', err, 'Invalid email or password. Please try again.');
        } finally {
          setIsSyncing(false);
        }
      })();

      return { ok: true };
    },
    [reportError]
  );

  const signUp = useCallback(
    (input: RegisterInput) => {
      const trimmedName = input.display_name.trim();
      const trimmedEmail = input.email.trim();
      if (!trimmedName) {
        return { ok: false, error: 'Please add a display name.' };
      }
      if (!trimmedEmail || !trimmedEmail.includes('@')) {
        return { ok: false, error: 'Please enter a valid email address.' };
      }
      const minLen = USE_MOCK_API ? 6 : 8;
      if (input.password.trim().length < minLen) {
        return {
          ok: false,
          error: `Password must be at least ${minLen} characters.`,
        };
      }
      if (USE_MOCK_API && !isAtLeast18(input.date_of_birth)) {
        return {
          ok: false,
          error:
            'Unalone is for adults 18 and older. Please enter a valid birth date (YYYY-MM-DD).',
        };
      }

      if (USE_MOCK_API) {
        const newUser: User = {
          id: `u_${Date.now()}`,
          email: trimmedEmail,
          display_name: trimmedName,
          initials: getInitialsFromName(trimmedName),
          bio: input.bio?.trim() ?? '',
          languages:
            input.languages && input.languages.length > 0 ? input.languages : ['English'],
          date_of_birth: input.date_of_birth.trim(),
          created_at: new Date().toISOString(),
          has_completed_first_meetup: false,
        };
        setUser(newUser);
        setSafetyTipDismissed(false);
        setHasTriggeredFirstJoin(false);
        return { ok: true };
      }

      // Live mode: let the Go backend enforce 18+ so 403 underage returns its exact message.
      setApiError(null);
      setIsSyncing(true);
      void (async () => {
        try {
          const session = await apiClient.register({
            email: trimmedEmail,
            password: input.password,
            display_name: trimmedName,
            date_of_birth: input.date_of_birth.trim(),
            bio: input.bio?.trim() || undefined,
            languages:
              input.languages && input.languages.length > 0 ? input.languages : ['English'],
          });
          setAuthToken(session.access_token);
          refreshTokenRef.current = session.refresh_token;
          userCacheRef.current.set(session.user.id, toPublicUser(session.user));
          setUser(session.user);
          setSafetyTipDismissed(false);
          setHasTriggeredFirstJoin(false);
        } catch (err) {
          if (isApiError(err) && err.status === 403 && err.code === 'underage') {
            reportError('Age requirement (18+)', err, 'users must be 18 or older');
          } else {
            reportError(
              'Could not create account',
              err,
              'Could not create your account. Please check your details and try again.'
            );
          }
        } finally {
          setIsSyncing(false);
        }
      })();

      return { ok: true };
    },
    [reportError]
  );

  const logOut = useCallback(() => {
    if (USE_MOCK_API) {
      setUser(null);
      return;
    }

    const tokenToRevoke = refreshTokenRef.current ?? undefined;
    void (async () => {
      try {
        await apiClient.logout(tokenToRevoke);
      } catch {
        // Logout proceeds cleanly even if the server is momentarily unreachable.
      }
    })();
    resetLiveState();
  }, [resetLiveState]);

  const deleteAccount = useCallback(() => {
    const activeUser = userRef.current;
    if (!activeUser) return;

    if (USE_MOCK_API) {
      const myId = activeUser.id;
      const now = new Date().toISOString();
      const closedMeetupIds = new Set(
        meetupsRef.current.filter((m) => m.creator_id === myId).map((m) => m.id)
      );

      setMeetups((prev) =>
        prev.map((m) => {
          if (m.creator_id === myId) {
            return {
              ...m,
              status: 'closed',
              closed_at: m.closed_at ?? now,
              updated_at: now,
              needs_reconfirmation: false,
              pending_request_id: undefined,
            };
          }
          if (m.participants.some((p) => p.id === myId)) {
            const nextParticipants = m.participants.filter((p) => p.id !== myId);
            return {
              ...m,
              participants: nextParticipants,
              participant_count: nextParticipants.length,
              membership_status: 'none',
              pending_request_id: undefined,
            };
          }
          return m;
        })
      );

      setJoinRequests((prev) => {
        const next: Record<string, JoinRequest[]> = {};
        for (const [meetupId, list] of Object.entries(prev)) {
          const wasClosed = closedMeetupIds.has(meetupId);
          next[meetupId] = list.map((r) => {
            if (r.status !== 'pending') return r;
            if (wasClosed) return { ...r, status: 'expired' };
            if (r.user_id === myId) return { ...r, status: 'cancelled' };
            return r;
          });
        }
        return next;
      });

      setMessages((prev) => {
        const next: Record<string, Message[]> = {};
        for (const [meetupId, list] of Object.entries(prev)) {
          next[meetupId] = list.filter((msg) => msg.sender_id !== myId);
        }
        return next;
      });

      setUser(null);
      return;
    }

    void (async () => {
      try {
        await apiClient.deleteMe();
        resetLiveState();
      } catch (err) {
        reportError(
          'Could not delete account',
          err,
          'Could not reach the server to delete your account. Please try again.'
        );
      }
    })();
  }, [reportError, resetLiveState]);

  const updateProfile = useCallback(
    (input: UpdateProfileInput) => {
      const previous = userRef.current;
      if (!previous) return;

      const cleanName = input.display_name.trim() || previous.display_name;
      const optimistic: User = {
        ...previous,
        display_name: cleanName,
        initials: getInitialsFromName(cleanName),
        bio: input.bio.trim(),
        languages: input.languages,
      };
      setUser(optimistic);

      if (USE_MOCK_API) return;

      void (async () => {
        try {
          const updated = await apiClient.updateMe({
            display_name: cleanName,
            bio: input.bio.trim(),
            languages: input.languages,
          });
          userCacheRef.current.set(updated.id, toPublicUser(updated));
          setUser((prev) => (prev && prev.id === updated.id ? updated : prev));
          setApiError(null);
        } catch (err) {
          setUser(previous);
          reportError(
            'Could not save profile',
            err,
            'Changes could not be saved right now. Please try again.'
          );
        }
      })();
    },
    [reportError]
  );

  const dismissSafetyTip = useCallback(() => {
    setSafetyTipDismissed(true);
  }, []);

  const clearFirstJoinBanner = useCallback(() => {
    setFirstJoinBannerMeetupId(null);
  }, []);

  const clearAcceptedBanner = useCallback(() => {
    setAcceptedBannerMeetupId(null);
  }, []);

  const createMeetup = useCallback(
    (input: CreateMeetupInput): Meetup => {
      const me = userRef.current ?? CURRENT_USER;
      const publicMe = toPublicUser(me);
      const now = new Date().toISOString();
      const approx = coordsForArea(input.approximate_area);
      const id = USE_MOCK_API ? `m_${Date.now()}` : `temp_mtp_${Date.now()}`;

      const newMeetup: Meetup = {
        id,
        creator_id: me.id,
        creator: publicMe,
        title: input.title.trim(),
        description: input.description.trim(),
        activity_category: input.activity_category,
        mode: input.mode,
        status: 'active',
        max_capacity: input.max_capacity,
        participant_count: 1, // creator counts as one participant
        languages: input.languages,
        approximate_area: input.approximate_area.trim(),
        approx_lat: approx.lat,
        approx_lng: approx.lng,
        exact_venue: {
          name: input.exact_venue.name.trim(),
          address: input.exact_venue.address.trim(),
          note: input.exact_venue.note?.trim() || undefined,
        },
        map_x: 0.28 + Math.random() * 0.44,
        map_y: 0.26 + Math.random() * 0.44,
        start_time: input.start_time?.trim() || undefined,
        created_at: now,
        updated_at: now,
        membership_status: 'creator',
        participants: [publicMe],
      };

      setMeetups((prev) => [newMeetup, ...prev]);
      setMessages((prev) => ({ ...prev, [id]: [] }));

      if (!USE_MOCK_API) {
        const createPromise = (async (): Promise<string | null> => {
          try {
            const view = await apiClient.createMeetup(input);
            serverMeetupIdRef.current.set(id, view.id);
            uiMeetupIdRef.current.set(view.id, id);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === id
                  ? mapMeetupViewToMeetup(view, {
                      currentUser: userRef.current,
                      existing: m,
                      creatorProfile: publicMe,
                      uiIdOverride: id, // keep route meetupId stable while mounted
                    })
                  : m
              )
            );
            setApiError(null);
            return view.id;
          } catch (err) {
            reportError(
              'Could not publish meetup',
              err,
              'Your meetup could not be saved to the server right now. Please try again.'
            );
            return null;
          } finally {
            pendingMeetupCreateRef.current.delete(id);
          }
        })();
        pendingMeetupCreateRef.current.set(id, createPromise);
      }

      return newMeetup;
    },
    [reportError]
  );

  const joinMeetup = useCallback(
    (meetupId: string) => {
      const activeUser = userRef.current;
      if (!activeUser) return { ok: false, error: 'Please log in to join a meetup.' };
      const target = meetupsRef.current.find((m) => m.id === meetupId);
      if (!target) return { ok: false, error: 'Meetup not found.' };
      if (target.status === 'closed') {
        return { ok: false, error: 'This meetup is closed.' };
      }
      if (isUserBlocked(target.creator_id)) {
        return { ok: false, error: 'You cannot join this meetup.' };
      }
      if (target.membership_status === 'joined' || target.membership_status === 'creator') {
        return { ok: true };
      }
      if (target.participant_count >= target.max_capacity) {
        return { ok: false, error: 'This meetup is full.' };
      }

      const publicMe = toPublicUser(activeUser);
      const snapshot = target;

      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? {
                ...m,
                membership_status: 'joined',
                participant_count: m.participant_count + 1,
                participants: m.participants.some((p) => p.id === publicMe.id)
                  ? m.participants
                  : [...m.participants, publicMe],
                updated_at: new Date().toISOString(),
              }
            : m
        )
      );

      if (!hasTriggeredFirstJoin) {
        setHasTriggeredFirstJoin(true);
        setFirstJoinBannerMeetupId(meetupId);
      }

      if (!USE_MOCK_API) {
        void (async () => {
          try {
            const serverId = await resolveServerMeetupId(meetupId);
            const updatedView = await apiClient.joinMeetup(serverId);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? mapMeetupViewToMeetup(updatedView, {
                      currentUser: userRef.current,
                      existing: m,
                      creatorProfile: userCacheRef.current.get(updatedView.creator_id),
                      uiIdOverride: meetupId,
                    })
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            setMeetups((prev) =>
              prev.map((m) => (m.id === meetupId ? snapshot : m))
            );
            reportError(
              'Could not join meetup',
              err,
              'Could not join this meetup right now. Please try again.'
            );
          }
        })();
      }

      return { ok: true };
    },
    [hasTriggeredFirstJoin, isUserBlocked, reportError, resolveServerMeetupId]
  );

  const requestToJoin = useCallback(
    (meetupId: string, note?: string) => {
      const activeUser = userRef.current;
      if (!activeUser) return { ok: false, error: 'Please log in first.' };
      const target = meetupsRef.current.find((m) => m.id === meetupId);
      if (!target) return { ok: false, error: 'Meetup not found.' };
      if (target.status === 'closed') {
        return { ok: false, error: 'This meetup is closed.' };
      }
      if (isUserBlocked(target.creator_id)) {
        return { ok: false, error: 'You cannot request to join this meetup.' };
      }
      if (target.participant_count >= target.max_capacity) {
        return { ok: false, error: 'This meetup is full.' };
      }
      if (target.membership_status === 'pending') {
        return { ok: true };
      }

      const tempReqId = USE_MOCK_API ? `req_${Date.now()}` : `temp_req_${Date.now()}`;
      const newReq: JoinRequest = {
        id: tempReqId,
        meetup_id: meetupId,
        user_id: activeUser.id,
        requester: toPublicUser(activeUser),
        message: note?.trim() || undefined,
        status: 'pending',
        created_at: new Date().toISOString(),
      };

      setJoinRequests((prev) => ({
        ...prev,
        [meetupId]: [...(prev[meetupId] ?? []), newReq],
      }));
      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? { ...m, membership_status: 'pending', pending_request_id: tempReqId }
            : m
        )
      );

      if (!USE_MOCK_API) {
        void (async () => {
          try {
            const serverMeetupId = await resolveServerMeetupId(meetupId);
            const created = await apiClient.requestToJoin(serverMeetupId, note);
            serverRequestIdRef.current.set(tempReqId, created.id);
            setJoinRequests((prev) => ({
              ...prev,
              [meetupId]: (prev[meetupId] ?? []).map((r) =>
                r.id === tempReqId
                  ? mapBackendJoinRequest(created, {
                      requesterProfile: toPublicUser(activeUser),
                      uiMeetupIdOverride: meetupId,
                    })
                  : r
              ),
            }));
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? { ...m, membership_status: 'pending', pending_request_id: created.id }
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            setJoinRequests((prev) => ({
              ...prev,
              [meetupId]: (prev[meetupId] ?? []).filter((r) => r.id !== tempReqId),
            }));
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? { ...m, membership_status: 'none', pending_request_id: undefined }
                  : m
              )
            );
            reportError(
              'Could not send request',
              err,
              'Could not send your join request right now. Please try again.'
            );
          }
        })();
      }

      return { ok: true };
    },
    [isUserBlocked, reportError, resolveServerMeetupId]
  );

  const cancelJoinRequest = useCallback(
    (meetupId: string) => {
      const activeUser = userRef.current;
      const target = meetupsRef.current.find((m) => m.id === meetupId);
      const pendingLocal = (joinRequestsRef.current[meetupId] ?? []).find(
        (r) => r.user_id === activeUser?.id && r.status === 'pending'
      );
      const requestId = target?.pending_request_id ?? pendingLocal?.id;

      setJoinRequests((prev) => {
        const current = prev[meetupId] ?? [];
        return {
          ...prev,
          [meetupId]: current.map((r) =>
            r.user_id === activeUser?.id && r.status === 'pending'
              ? { ...r, status: 'cancelled' }
              : r
          ),
        };
      });
      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? { ...m, membership_status: 'none', pending_request_id: undefined }
            : m
        )
      );

      if (!USE_MOCK_API && requestId) {
        const serverReqId = serverRequestIdRef.current.get(requestId) ?? requestId;
        void (async () => {
          try {
            await apiClient.cancelRequest(serverReqId);
            setApiError(null);
          } catch (err) {
            reportError(
              'Could not cancel request',
              err,
              'Could not cancel your request right now. Please try again.'
            );
          }
        })();
      }
    },
    [reportError]
  );

  const closeMeetup = useCallback(
    (meetupId: string) => {
      const now = new Date().toISOString();
      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? {
                ...m,
                status: 'closed',
                closed_at: now,
                updated_at: now,
                needs_reconfirmation: false,
                pending_request_id: undefined,
              }
            : m
        )
      );
      setJoinRequests((prev) => {
        const existing = prev[meetupId];
        if (!existing) return prev;
        return {
          ...prev,
          [meetupId]: existing.map((r) =>
            r.status === 'pending' ? { ...r, status: 'expired' } : r
          ),
        };
      });

      if (!USE_MOCK_API) {
        void (async () => {
          try {
            const serverId = await resolveServerMeetupId(meetupId);
            const closedView = await apiClient.closeMeetup(serverId);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? mapMeetupViewToMeetup(closedView, {
                      currentUser: userRef.current,
                      existing: m,
                      creatorProfile: userCacheRef.current.get(closedView.creator_id),
                      uiIdOverride: meetupId,
                    })
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            reportError(
              'Could not close meetup',
              err,
              'Could not close the meetup right now. Please try again.'
            );
          }
        })();
      }
    },
    [reportError, resolveServerMeetupId]
  );

  const confirmMeetup = useCallback(
    (meetupId: string) => {
      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? { ...m, needs_reconfirmation: false, updated_at: new Date().toISOString() }
            : m
        )
      );

      if (!USE_MOCK_API) {
        void (async () => {
          try {
            const serverId = await resolveServerMeetupId(meetupId);
            const updatedView = await apiClient.confirmMeetup(serverId);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? mapMeetupViewToMeetup(updatedView, {
                      currentUser: userRef.current,
                      existing: m,
                      creatorProfile: userCacheRef.current.get(updatedView.creator_id),
                      uiIdOverride: meetupId,
                    })
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            reportError(
              'Could not confirm meetup',
              err,
              'Could not confirm right now. Please try again.'
            );
          }
        })();
      }
    },
    [reportError, resolveServerMeetupId]
  );

  const leaveMeetup = useCallback(
    (meetupId: string): { closedMeetup: boolean } => {
      const target = meetupsRef.current.find((m) => m.id === meetupId);
      const activeUser = userRef.current;
      if (!target || !activeUser) return { closedMeetup: false };

      // Creator leaving closes the meetup (matches backend ErrCreatorMustClose rule).
      if (target.creator_id === activeUser.id || target.membership_status === 'creator') {
        closeMeetup(meetupId);
        return { closedMeetup: true };
      }

      const snapshot = target;
      setMeetups((prev) =>
        prev.map((m) => {
          if (m.id !== meetupId) return m;
          const nextParticipants = m.participants.filter((p) => p.id !== activeUser.id);
          return {
            ...m,
            membership_status: 'none',
            participants: nextParticipants,
            participant_count: Math.max(0, nextParticipants.length),
            exact_venue: undefined,
          };
        })
      );

      if (!USE_MOCK_API) {
        void (async () => {
          try {
            const serverId = await resolveServerMeetupId(meetupId);
            const updatedView = await apiClient.leaveMeetup(serverId);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? mapMeetupViewToMeetup(updatedView, {
                      currentUser: userRef.current,
                      existing: { ...m, exact_venue: undefined, membership_status: 'none' },
                      creatorProfile: userCacheRef.current.get(updatedView.creator_id),
                      uiIdOverride: meetupId,
                    })
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            setMeetups((prev) => prev.map((m) => (m.id === meetupId ? snapshot : m)));
            reportError(
              'Could not leave meetup',
              err,
              'Could not leave this meetup right now. Please try again.'
            );
          }
        })();
      }

      return { closedMeetup: false };
    },
    [closeMeetup, reportError, resolveServerMeetupId]
  );

  const acceptRequest = useCallback(
    (meetupId: string, requestId: string) => {
      const meetup = meetupsRef.current.find((m) => m.id === meetupId);
      const req = (joinRequestsRef.current[meetupId] ?? []).find((r) => r.id === requestId);
      if (!meetup || !req) {
        return { ok: false, error: 'Request not found.' };
      }
      if (req.status !== 'pending') {
        return { ok: false, error: 'This request is no longer pending.' };
      }
      if (meetup.status === 'closed') {
        return { ok: false, error: 'This meetup is closed.' };
      }
      const alreadyParticipant = meetup.participants.some((p) => p.id === req.requester.id);
      if (!alreadyParticipant && meetup.participant_count >= meetup.max_capacity) {
        return { ok: false, error: 'This meetup is already full.' };
      }

      const prevMeetupSnapshot = meetup;
      setJoinRequests((prev) => ({
        ...prev,
        [meetupId]: (prev[meetupId] ?? []).map((r) =>
          r.id === requestId ? { ...r, status: 'accepted' } : r
        ),
      }));
      setMeetups((prev) =>
        prev.map((m) => {
          if (m.id !== meetupId) return m;
          const exists = m.participants.some((p) => p.id === req.requester.id);
          const nextParticipants = exists ? m.participants : [...m.participants, req.requester];
          return {
            ...m,
            participant_count: nextParticipants.length,
            participants: nextParticipants,
            updated_at: new Date().toISOString(),
          };
        })
      );

      if (userRef.current && req.user_id === userRef.current.id) {
        setAcceptedBannerMeetupId(meetupId);
      }

      if (!USE_MOCK_API) {
        const serverReqId = serverRequestIdRef.current.get(requestId) ?? requestId;
        void (async () => {
          try {
            const result = await apiClient.acceptRequest(serverReqId);
            setMeetups((prev) =>
              prev.map((m) =>
                m.id === meetupId
                  ? mapMeetupViewToMeetup(result.meetup, {
                      currentUser: userRef.current,
                      existing: m,
                      creatorProfile: userCacheRef.current.get(result.meetup.creator_id),
                      uiIdOverride: meetupId,
                    })
                  : m
              )
            );
            setApiError(null);
          } catch (err) {
            setJoinRequests((prev) => ({
              ...prev,
              [meetupId]: (prev[meetupId] ?? []).map((r) =>
                r.id === requestId ? { ...r, status: 'pending' } : r
              ),
            }));
            setMeetups((prev) =>
              prev.map((m) => (m.id === meetupId ? prevMeetupSnapshot : m))
            );
            reportError(
              'Could not accept request',
              err,
              'Could not accept this request right now. Please try again.'
            );
          }
        })();
      }

      return { ok: true };
    },
    [reportError]
  );

  const rejectRequest = useCallback(
    (meetupId: string, requestId: string) => {
      setJoinRequests((prev) => ({
        ...prev,
        [meetupId]: (prev[meetupId] ?? []).map((r) =>
          r.id === requestId ? { ...r, status: 'rejected' } : r
        ),
      }));

      if (!USE_MOCK_API) {
        const serverReqId = serverRequestIdRef.current.get(requestId) ?? requestId;
        void (async () => {
          try {
            await apiClient.rejectRequest(serverReqId);
            setApiError(null);
          } catch (err) {
            setJoinRequests((prev) => ({
              ...prev,
              [meetupId]: (prev[meetupId] ?? []).map((r) =>
                r.id === requestId ? { ...r, status: 'pending' } : r
              ),
            }));
            reportError(
              'Could not decline request',
              err,
              'Could not decline this request right now. Please try again.'
            );
          }
        })();
      }
    },
    [reportError]
  );

  const subscribeToMeetupSocket = useCallback(
    async (uiMeetupId: string) => {
      if (USE_MOCK_API || typeof WebSocket === 'undefined') return;
      const token = getAuthToken();
      if (!token) return;

      const serverMeetupId = await resolveServerMeetupId(uiMeetupId);
      if (wsRef.current?.meetupId === serverMeetupId) return;

      closeSocket();
      try {
        const ws = new WebSocket(getWebSocketUrl(serverMeetupId, token));
        wsRef.current = { meetupId: serverMeetupId, socket: ws };

        ws.onmessage = (event) => {
          try {
            const raw = JSON.parse(String(event.data)) as {
              type?: string;
              payload?: {
                id?: string;
                meetup_id?: string;
                sender_id?: string;
                type?: 'text' | 'sticker';
                body?: string;
                sticker_id?: string;
                created_at?: string;
              };
            };
            const payload = raw.payload;
            if (raw.type !== 'chat.message_created' || !payload?.id) return;
            const messageId = payload.id;
            const senderId = payload.sender_id ?? '';
            const cachedName =
              userCacheRef.current.get(senderId)?.display_name ??
              (userRef.current?.id === senderId ? userRef.current.display_name : 'Member');

            const mapped = mapBackendMessage(
              {
                id: messageId,
                meetup_id: payload.meetup_id ?? serverMeetupId,
                sender_id: senderId,
                type: payload.type === 'sticker' ? 'sticker' : 'text',
                body: payload.body,
                sticker_id: payload.sticker_id,
                created_at: payload.created_at ?? new Date().toISOString(),
              },
              { senderName: cachedName, uiMeetupIdOverride: uiMeetupId }
            );

            setMessages((prev) => {
              const existing = prev[uiMeetupId] ?? [];
              if (existing.some((m) => m.id === mapped.id)) return prev;
              return { ...prev, [uiMeetupId]: [...existing, mapped] };
            });

            if (senderId && !userCacheRef.current.has(senderId)) {
              void resolvePublicUser(senderId).then((profile) => {
                if (!profile) return;
                setMessages((prev) => ({
                  ...prev,
                  [uiMeetupId]: (prev[uiMeetupId] ?? []).map((m) =>
                    m.sender_id === senderId ? { ...m, sender_name: profile.display_name } : m
                  ),
                }));
              });
            }
          } catch {
            // Ignore malformed transient frames.
          }
        };

        ws.onerror = () => {
          // Chat remains usable via REST fallback.
        };
        ws.onclose = () => {
          if (wsRef.current?.socket === ws) {
            wsRef.current = null;
          }
        };
      } catch {
        // Ignore socket construction errors; REST still works.
      }
    },
    [closeSocket, resolvePublicUser, resolveServerMeetupId]
  );

  const loadMessages = useCallback(
    async (meetupId: string): Promise<Message[]> => {
      if (USE_MOCK_API) {
        return messagesRef.current[meetupId] ?? [];
      }
      if (!getAuthToken()) return [];

      try {
        const serverId = await resolveServerMeetupId(meetupId);
        const backendMsgs = await apiClient.getMessages(serverId);
        const uniqueSenders = Array.from(new Set(backendMsgs.map((m) => m.sender_id)));
        await Promise.all(uniqueSenders.map((sid) => resolvePublicUser(sid)));

        const mapped = backendMsgs.map((msg) => {
          const senderName =
            userCacheRef.current.get(msg.sender_id)?.display_name ??
            (userRef.current?.id === msg.sender_id
              ? userRef.current.display_name
              : 'Member');
          return mapBackendMessage(msg, { senderName, uiMeetupIdOverride: meetupId });
        });

        setMessages((prev) => {
          const failedLocal = (prev[meetupId] ?? []).filter(
            (m) => m.send_status === 'failed'
          );
          return {
            ...prev,
            [meetupId]: [...mapped, ...failedLocal],
          };
        });
        setApiError(null);
        void subscribeToMeetupSocket(meetupId);
        return mapped;
      } catch (err) {
        setApiError(
          getFriendlyErrorMessage(err, 'Could not load messages right now. Please retry.')
        );
        return messagesRef.current[meetupId] ?? [];
      }
    },
    [resolvePublicUser, resolveServerMeetupId, subscribeToMeetupSocket]
  );

  const sendMessage = useCallback(
    async (meetupId: string, input: SendMessageInput): Promise<Message | null> => {
      const activeUser = userRef.current;
      if (!activeUser) return null;
      const target = meetupsRef.current.find((m) => m.id === meetupId);
      if (!target || target.status === 'closed') return null;

      if (input.type === 'text' && !(input.text ?? '').trim()) {
        return null;
      }

      const localId = `msg_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`;
      const trimmedText = input.type === 'text' ? input.text?.trim() : undefined;

      const optimistic: Message = {
        id: localId,
        meetup_id: meetupId,
        sender_id: activeUser.id,
        sender_name: activeUser.display_name,
        type: input.type,
        text: trimmedText,
        sticker_id: input.type === 'sticker' ? input.sticker_id : undefined,
        created_at: new Date().toISOString(),
        send_status: preview.isOffline ? 'failed' : USE_MOCK_API ? 'sent' : 'sending',
      };

      setMessages((prev) => ({
        ...prev,
        [meetupId]: [...(prev[meetupId] ?? []), optimistic],
      }));

      if (USE_MOCK_API || preview.isOffline) {
        return optimistic;
      }

      try {
        const serverId = await resolveServerMeetupId(meetupId);
        const sent = await apiClient.sendMessage(serverId, {
          type: input.type,
          text: trimmedText,
          sticker_id: input.sticker_id,
        });
        const mapped = mapBackendMessage(sent, {
          senderName: activeUser.display_name,
          uiMeetupIdOverride: meetupId,
        });
        setMessages((prev) => {
          const list = prev[meetupId] ?? [];
          const withoutDuplicate = list.filter((m) => m.id !== mapped.id);
          return {
            ...prev,
            [meetupId]: withoutDuplicate.map((m) => (m.id === localId ? mapped : m)),
          };
        });
        setApiError(null);
        return mapped;
      } catch (err) {
        setMessages((prev) => ({
          ...prev,
          [meetupId]: (prev[meetupId] ?? []).map((m) =>
            m.id === localId ? { ...m, send_status: 'failed' } : m
          ),
        }));
        setApiError(
          getFriendlyErrorMessage(
            err,
            'Message could not be sent. Tap Retry when you are back online.'
          )
        );
        return null;
      }
    },
    [preview.isOffline, resolveServerMeetupId]
  );

  const sendTextMessage = useCallback(
    (meetupId: string, text: string) => {
      void sendMessage(meetupId, { type: 'text', text });
    },
    [sendMessage]
  );

  const sendStickerMessage = useCallback(
    (meetupId: string, stickerId: StickerId) => {
      void sendMessage(meetupId, { type: 'sticker', sticker_id: stickerId });
    },
    [sendMessage]
  );

  const retryMessage = useCallback(
    (meetupId: string, messageId: string) => {
      if (preview.isOffline) {
        // Still offline — keep failed state so the user can retry once reconnected.
        return;
      }
      if (USE_MOCK_API) {
        setMessages((prev) => ({
          ...prev,
          [meetupId]: (prev[meetupId] ?? []).map((msg) =>
            msg.id === messageId ? { ...msg, send_status: 'sent' } : msg
          ),
        }));
        return;
      }

      const failed = (messagesRef.current[meetupId] ?? []).find(
        (msg) => msg.id === messageId
      );
      if (!failed || failed.type === 'system') return;

      setMessages((prev) => ({
        ...prev,
        [meetupId]: (prev[meetupId] ?? []).map((msg) =>
          msg.id === messageId ? { ...msg, send_status: 'sending' } : msg
        ),
      }));

      void (async () => {
        try {
          const serverId = await resolveServerMeetupId(meetupId);
          const sent = await apiClient.sendMessage(serverId, {
            type: failed.type === 'sticker' ? 'sticker' : 'text',
            text: failed.text,
            sticker_id: failed.sticker_id,
          });
          const mapped = mapBackendMessage(sent, {
            senderName: userRef.current?.display_name ?? failed.sender_name,
            uiMeetupIdOverride: meetupId,
          });
          setMessages((prev) => {
            const list = prev[meetupId] ?? [];
            const withoutDup = list.filter((m) => m.id !== mapped.id);
            return {
              ...prev,
              [meetupId]: withoutDup.map((msg) => (msg.id === messageId ? mapped : msg)),
            };
          });
          setApiError(null);
        } catch (err) {
          setMessages((prev) => ({
            ...prev,
            [meetupId]: (prev[meetupId] ?? []).map((msg) =>
              msg.id === messageId ? { ...msg, send_status: 'failed' } : msg
            ),
          }));
          setApiError(
            getFriendlyErrorMessage(err, 'Still unable to send message. Please try again.')
          );
        }
      })();
    },
    [preview.isOffline, resolveServerMeetupId]
  );

  const blockUser = useCallback(
    (target: PublicUser) => {
      setBlockedUsers((prev) => {
        if (prev.some((b) => b.user.id === target.id)) return prev;
        return [
          {
            id: `b_${Date.now()}`,
            user: target,
            blocked_at: new Date().toISOString(),
          },
          ...prev,
        ];
      });

      if (USE_MOCK_API) return;

      void (async () => {
        try {
          await apiClient.blockUser(target.id);
          setApiError(null);
        } catch (err) {
          setBlockedUsers((prev) => prev.filter((b) => b.user.id !== target.id));
          reportError(
            'Could not block user',
            err,
            'Could not block this user right now. Please try again.'
          );
        }
      })();
    },
    [reportError]
  );

  const unblockUser = useCallback(
    (userId: string) => {
      const removed = blockedUsers.find((b) => b.user.id === userId);
      setBlockedUsers((prev) => prev.filter((b) => b.user.id !== userId));

      if (USE_MOCK_API) return;

      void (async () => {
        try {
          await apiClient.unblockUser(userId);
          setApiError(null);
        } catch (err) {
          if (removed) {
            setBlockedUsers((prev) => [removed, ...prev]);
          }
          reportError(
            'Could not unblock user',
            err,
            'Could not unblock this user right now. Please try again.'
          );
        }
      })();
    },
    [blockedUsers, reportError]
  );

  const submitReport = useCallback(
    (payload: ReportPayload) => {
      setReportsCount((count) => count + 1);

      if (USE_MOCK_API) return;

      void (async () => {
        try {
          await apiClient.createReport(payload);
          setApiError(null);
        } catch (err) {
          reportError(
            'Could not submit report',
            err,
            'Your report could not be sent right now. Please try again.'
          );
        }
      })();
    },
    [reportError]
  );

  const setPreviewFlag = useCallback(
    <K extends keyof PreviewFlags>(key: K, value: PreviewFlags[K]) => {
      setPreview((prev) => ({ ...prev, [key]: value }));
    },
    []
  );

  const resetSafetyTip = useCallback(() => {
    setSafetyTipDismissed(false);
  }, []);

  const triggerLocationRetry = useCallback(() => {
    setPreview((prev) => ({ ...prev, locationDeclined: false }));
    if (!USE_MOCK_API && getAuthToken()) {
      void refreshNearbyMeetups();
    }
  }, [refreshNearbyMeetups]);

  const value = useMemo<AppContextValue>(
    () => ({
      isAuthenticated: user !== null,
      user,
      meetups,
      joinRequests,
      messages,
      blockedUsers,
      reportsCount,
      safetyTipDismissed,
      firstJoinBannerMeetupId,
      acceptedBannerMeetupId,
      preview,
      apiError,
      isSyncing,
      signIn,
      signUp,
      logOut,
      deleteAccount,
      updateProfile,
      dismissSafetyTip,
      clearFirstJoinBanner,
      clearAcceptedBanner,
      clearApiError,
      refreshNearbyMeetups,
      createMeetup,
      joinMeetup,
      requestToJoin,
      cancelJoinRequest,
      closeMeetup,
      confirmMeetup,
      leaveMeetup,
      acceptRequest,
      rejectRequest,
      loadMessages,
      sendMessage,
      sendTextMessage,
      sendStickerMessage,
      retryMessage,
      blockUser,
      unblockUser,
      submitReport,
      isUserBlocked,
      setPreviewFlag,
      resetSafetyTip,
      triggerLocationRetry,
    }),
    [
      user,
      meetups,
      joinRequests,
      messages,
      blockedUsers,
      reportsCount,
      safetyTipDismissed,
      firstJoinBannerMeetupId,
      acceptedBannerMeetupId,
      preview,
      apiError,
      isSyncing,
      signIn,
      signUp,
      logOut,
      deleteAccount,
      updateProfile,
      dismissSafetyTip,
      clearFirstJoinBanner,
      clearAcceptedBanner,
      clearApiError,
      refreshNearbyMeetups,
      createMeetup,
      joinMeetup,
      requestToJoin,
      cancelJoinRequest,
      closeMeetup,
      confirmMeetup,
      leaveMeetup,
      acceptRequest,
      rejectRequest,
      loadMessages,
      sendMessage,
      sendTextMessage,
      sendStickerMessage,
      retryMessage,
      blockUser,
      unblockUser,
      submitReport,
      isUserBlocked,
      setPreviewFlag,
      resetSafetyTip,
      triggerLocationRetry,
    ]
  );

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp(): AppContextValue {
  const ctx = useContext(AppContext);
  if (!ctx) {
    throw new Error('useApp must be used within an AppProvider');
  }
  return ctx;
}
