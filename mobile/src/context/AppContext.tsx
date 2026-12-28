import React, { createContext, useCallback, useContext, useMemo, useState } from 'react';
import {
  CURRENT_USER,
  INITIAL_BLOCKED_USERS,
  INITIAL_JOIN_REQUESTS,
  INITIAL_MEETUPS,
  INITIAL_MESSAGES,
} from '../data/mockData';
import { ColorSchemeName } from '../theme/tokens';
import {
  BlockedUser,
  CreateMeetupInput,
  JoinRequest,
  LoginInput,
  Meetup,
  Message,
  PublicUser,
  RegisterInput,
  ReportPayload,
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

  // Meetups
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

function getInitials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return 'U';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
}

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

export function AppProvider({ children }: { children: React.ReactNode }) {
  // Start signed in for immediate preview of the Warm Circle experience.
  // Logging out or deleting account returns cleanly to the Login / Sign Up flow.
  const [user, setUser] = useState<User | null>(CURRENT_USER);
  const [meetups, setMeetups] = useState<Meetup[]>(INITIAL_MEETUPS);
  const [joinRequests, setJoinRequests] =
    useState<Record<string, JoinRequest[]>>(INITIAL_JOIN_REQUESTS);
  const [messages, setMessages] =
    useState<Record<string, Message[]>>(INITIAL_MESSAGES);
  const [blockedUsers, setBlockedUsers] =
    useState<BlockedUser[]>(INITIAL_BLOCKED_USERS);
  const [reportsCount, setReportsCount] = useState(0);
  const [safetyTipDismissed, setSafetyTipDismissed] = useState(false);
  const [firstJoinBannerMeetupId, setFirstJoinBannerMeetupId] = useState<string | null>(null);
  const [acceptedBannerMeetupId, setAcceptedBannerMeetupId] = useState<string | null>(null);
  const [hasTriggeredFirstJoin, setHasTriggeredFirstJoin] = useState(false);

  const [preview, setPreview] = useState<PreviewFlags>({
    isOffline: false,
    locationDeclined: false,
    isLoadingMeetups: false,
    forceEmptyNearby: false,
    themeOverride: undefined,
  });

  const isUserBlocked = useCallback(
    (userId: string) => blockedUsers.some((entry) => entry.user.id === userId),
    [blockedUsers]
  );

  const signIn = useCallback((input: LoginInput) => {
    const trimmedEmail = input.email.trim();
    if (!trimmedEmail || !trimmedEmail.includes('@')) {
      return { ok: false, error: 'Please enter a valid email address.' };
    }
    if (input.password.trim().length < 6) {
      return { ok: false, error: 'Password must be at least 6 characters.' };
    }
    setUser((prev) => ({
      ...(prev ?? CURRENT_USER),
      email: trimmedEmail,
    }));
    return { ok: true };
  }, []);

  const signUp = useCallback((input: RegisterInput) => {
    const trimmedName = input.display_name.trim();
    const trimmedEmail = input.email.trim();
    if (!trimmedName) {
      return { ok: false, error: 'Please add a display name.' };
    }
    if (!trimmedEmail || !trimmedEmail.includes('@')) {
      return { ok: false, error: 'Please enter a valid email address.' };
    }
    if (input.password.trim().length < 6) {
      return { ok: false, error: 'Password must be at least 6 characters.' };
    }
    if (!isAtLeast18(input.date_of_birth)) {
      return {
        ok: false,
        error: 'Unalone is for adults 18 and older. Please enter a valid birth date (YYYY-MM-DD).',
      };
    }

    const newUser: User = {
      id: `u_${Date.now()}`,
      email: trimmedEmail,
      display_name: trimmedName,
      initials: getInitials(trimmedName),
      bio: input.bio?.trim() ?? '',
      languages: input.languages && input.languages.length > 0 ? input.languages : ['English'],
      date_of_birth: input.date_of_birth.trim(),
      created_at: new Date().toISOString(),
      has_completed_first_meetup: false,
    };

    setUser(newUser);
    setSafetyTipDismissed(false);
    setHasTriggeredFirstJoin(false);
    return { ok: true };
  }, []);

  const logOut = useCallback(() => {
    setUser(null);
  }, []);

  const deleteAccount = useCallback(() => {
    if (!user) return;
    const myId = user.id;
    const now = new Date().toISOString();
    const closedMeetupIds = new Set(
      meetups.filter((m) => m.creator_id === myId).map((m) => m.id)
    );

    // Close active meetups created by this user & remove them from participants.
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

    // Expire all pending requests on meetups closed due to creator deletion,
    // and cancel the deleted user's own pending requests elsewhere.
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

    // Remove the deleted user's messages.
    setMessages((prev) => {
      const next: Record<string, Message[]> = {};
      for (const [meetupId, list] of Object.entries(prev)) {
        next[meetupId] = list.filter((msg) => msg.sender_id !== myId);
      }
      return next;
    });

    setUser(null);
  }, [user, meetups]);

  const updateProfile = useCallback((input: UpdateProfileInput) => {
    setUser((prev) => {
      if (!prev) return prev;
      const cleanName = input.display_name.trim() || prev.display_name;
      return {
        ...prev,
        display_name: cleanName,
        initials: getInitials(cleanName),
        bio: input.bio.trim(),
        languages: input.languages,
      };
    });
  }, []);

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
      const me = user ?? CURRENT_USER;
      const publicMe: PublicUser = {
        id: me.id,
        display_name: me.display_name,
        bio: me.bio,
        languages: me.languages,
        initials: me.initials,
      };
      const now = new Date().toISOString();
      const id = `m_${Date.now()}`;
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
        approx_lat: 12.95 + (Math.random() - 0.5) * 0.04,
        approx_lng: 77.61 + (Math.random() - 0.5) * 0.04,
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
      return newMeetup;
    },
    [user]
  );

  const joinMeetup = useCallback(
    (meetupId: string) => {
      if (!user) return { ok: false, error: 'Please log in to join a meetup.' };
      const target = meetups.find((m) => m.id === meetupId);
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

      const publicMe: PublicUser = {
        id: user.id,
        display_name: user.display_name,
        bio: user.bio,
        languages: user.languages,
        initials: user.initials,
      };

      setMeetups((prev) =>
        prev.map((m) =>
          m.id === meetupId
            ? {
                ...m,
                membership_status: 'joined',
                participant_count: m.participant_count + 1,
                participants: [...m.participants, publicMe],
                updated_at: new Date().toISOString(),
              }
            : m
        )
      );

      if (!hasTriggeredFirstJoin) {
        setHasTriggeredFirstJoin(true);
        setFirstJoinBannerMeetupId(meetupId);
      }

      return { ok: true };
    },
    [user, meetups, isUserBlocked, hasTriggeredFirstJoin]
  );

  const requestToJoin = useCallback(
    (meetupId: string, note?: string) => {
      if (!user) return { ok: false, error: 'Please log in first.' };
      const target = meetups.find((m) => m.id === meetupId);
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

      const reqId = `req_${Date.now()}`;
      const newReq: JoinRequest = {
        id: reqId,
        meetup_id: meetupId,
        user_id: user.id,
        requester: {
          id: user.id,
          display_name: user.display_name,
          bio: user.bio,
          languages: user.languages,
          initials: user.initials,
        },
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
            ? { ...m, membership_status: 'pending', pending_request_id: reqId }
            : m
        )
      );
      return { ok: true };
    },
    [user, meetups, isUserBlocked]
  );

  const cancelJoinRequest = useCallback((meetupId: string) => {
    setJoinRequests((prev) => {
      const current = prev[meetupId] ?? [];
      return {
        ...prev,
        [meetupId]: current.map((r) =>
          r.user_id === user?.id && r.status === 'pending'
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
  }, [user]);

  const closeMeetup = useCallback((meetupId: string) => {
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
    // Closing expires all pending requests.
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
  }, []);

  const confirmMeetup = useCallback((meetupId: string) => {
    setMeetups((prev) =>
      prev.map((m) =>
        m.id === meetupId
          ? { ...m, needs_reconfirmation: false, updated_at: new Date().toISOString() }
          : m
      )
    );
  }, []);

  const leaveMeetup = useCallback(
    (meetupId: string): { closedMeetup: boolean } => {
      const target = meetups.find((m) => m.id === meetupId);
      if (!target || !user) return { closedMeetup: false };

      // Creator leaving closes the meetup.
      if (target.creator_id === user.id || target.membership_status === 'creator') {
        closeMeetup(meetupId);
        return { closedMeetup: true };
      }

      setMeetups((prev) =>
        prev.map((m) => {
          if (m.id !== meetupId) return m;
          const nextParticipants = m.participants.filter((p) => p.id !== user.id);
          return {
            ...m,
            membership_status: 'none',
            participants: nextParticipants,
            participant_count: nextParticipants.length,
          };
        })
      );
      return { closedMeetup: false };
    },
    [meetups, user, closeMeetup]
  );

  const acceptRequest = useCallback(
    (meetupId: string, requestId: string) => {
      const meetup = meetups.find((m) => m.id === meetupId);
      const req = (joinRequests[meetupId] ?? []).find((r) => r.id === requestId);
      if (!meetup || !req) {
        return { ok: false, error: 'Request not found.' };
      }
      if (req.status !== 'pending') {
        return { ok: false, error: 'This request is no longer pending.' };
      }
      if (meetup.status === 'closed') {
        return { ok: false, error: 'This meetup is closed.' };
      }
      const alreadyParticipant = meetup.participants.some(
        (p) => p.id === req.requester.id
      );
      if (!alreadyParticipant && meetup.participant_count >= meetup.max_capacity) {
        return { ok: false, error: 'This meetup is already full.' };
      }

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
          const nextParticipants = exists
            ? m.participants
            : [...m.participants, req.requester];
          return {
            ...m,
            participant_count: nextParticipants.length,
            participants: nextParticipants,
            updated_at: new Date().toISOString(),
          };
        })
      );
      // Only show the "Good news, there's a spot for you." banner to the accepted requester, not the host.
      if (user && req.user_id === user.id) {
        setAcceptedBannerMeetupId(meetupId);
      }
      return { ok: true };
    },
    [meetups, joinRequests, user]
  );

  const rejectRequest = useCallback((meetupId: string, requestId: string) => {
    setJoinRequests((prev) => ({
      ...prev,
      [meetupId]: (prev[meetupId] ?? []).map((r) =>
        r.id === requestId ? { ...r, status: 'rejected' } : r
      ),
    }));
  }, []);

  const sendTextMessage = useCallback(
    (meetupId: string, text: string) => {
      const trimmed = text.trim();
      if (!trimmed || !user) return;
      const target = meetups.find((m) => m.id === meetupId);
      if (!target || target.status === 'closed') return;

      const msg: Message = {
        id: `msg_${Date.now()}`,
        meetup_id: meetupId,
        sender_id: user.id,
        sender_name: user.display_name,
        type: 'text',
        text: trimmed,
        created_at: new Date().toISOString(),
        send_status: preview.isOffline ? 'failed' : 'sent',
      };
      setMessages((prev) => ({
        ...prev,
        [meetupId]: [...(prev[meetupId] ?? []), msg],
      }));
    },
    [user, meetups, preview.isOffline]
  );

  const sendStickerMessage = useCallback(
    (meetupId: string, stickerId: StickerId) => {
      if (!user) return;
      const target = meetups.find((m) => m.id === meetupId);
      if (!target || target.status === 'closed') return;

      const msg: Message = {
        id: `msg_${Date.now()}`,
        meetup_id: meetupId,
        sender_id: user.id,
        sender_name: user.display_name,
        type: 'sticker',
        sticker_id: stickerId,
        created_at: new Date().toISOString(),
        send_status: preview.isOffline ? 'failed' : 'sent',
      };
      setMessages((prev) => ({
        ...prev,
        [meetupId]: [...(prev[meetupId] ?? []), msg],
      }));
    },
    [user, meetups, preview.isOffline]
  );

  const retryMessage = useCallback(
    (meetupId: string, messageId: string) => {
      if (preview.isOffline) {
        // Still offline — keep failed state so the user can retry once reconnected.
        return;
      }
      setMessages((prev) => ({
        ...prev,
        [meetupId]: (prev[meetupId] ?? []).map((msg) =>
          msg.id === messageId ? { ...msg, send_status: 'sent' } : msg
        ),
      }));
    },
    [preview.isOffline]
  );

  const blockUser = useCallback((target: PublicUser) => {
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
  }, []);

  const unblockUser = useCallback((userId: string) => {
    setBlockedUsers((prev) => prev.filter((b) => b.user.id !== userId));
  }, []);

  const submitReport = useCallback((_payload: ReportPayload) => {
    setReportsCount((count) => count + 1);
  }, []);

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
  }, []);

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
      signIn,
      signUp,
      logOut,
      deleteAccount,
      updateProfile,
      dismissSafetyTip,
      clearFirstJoinBanner,
      clearAcceptedBanner,
      createMeetup,
      joinMeetup,
      requestToJoin,
      cancelJoinRequest,
      closeMeetup,
      confirmMeetup,
      leaveMeetup,
      acceptRequest,
      rejectRequest,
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
      signIn,
      signUp,
      logOut,
      deleteAccount,
      updateProfile,
      dismissSafetyTip,
      clearFirstJoinBanner,
      clearAcceptedBanner,
      createMeetup,
      joinMeetup,
      requestToJoin,
      cancelJoinRequest,
      closeMeetup,
      confirmMeetup,
      leaveMeetup,
      acceptRequest,
      rejectRequest,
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
