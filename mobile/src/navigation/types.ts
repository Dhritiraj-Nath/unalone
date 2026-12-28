import { NavigatorScreenParams } from '@react-navigation/native';

export type MainTabParamList = {
  Discover: undefined;
  MyMeetups: undefined;
  Create: undefined;
  Profile: undefined;
};

export type AuthStackParamList = {
  Login: undefined;
  SignUp: undefined;
};

export type RootStackParamList = {
  MainTabs: NavigatorScreenParams<MainTabParamList> | undefined;
  MeetupDetails: { meetupId: string };
  MeetupRoom: { meetupId: string };
  JoinRequests: { meetupId: string };
};
