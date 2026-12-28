import React from 'react';
import {
  DarkTheme,
  DefaultTheme,
  NavigationContainer,
  Theme as NavTheme,
} from '@react-navigation/native';
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { CreateMeetupScreen } from '../screens/CreateMeetupScreen';
import { DiscoverScreen } from '../screens/DiscoverScreen';
import { JoinRequestsScreen } from '../screens/JoinRequestsScreen';
import { LoginScreen } from '../screens/LoginScreen';
import { MeetupDetailsScreen } from '../screens/MeetupDetailsScreen';
import { MeetupRoomScreen } from '../screens/MeetupRoomScreen';
import { MyMeetupsScreen } from '../screens/MyMeetupsScreen';
import { ProfileScreen } from '../screens/ProfileScreen';
import { SignUpScreen } from '../screens/SignUpScreen';
import {
  AuthStackParamList,
  MainTabParamList,
  RootStackParamList,
} from './types';

const AuthStack = createNativeStackNavigator<AuthStackParamList>();
const RootStack = createNativeStackNavigator<RootStackParamList>();
const Tab = createBottomTabNavigator<MainTabParamList>();

function MainTabs() {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  return (
    <Tab.Navigator
      screenOptions={({ route }) => ({
        headerShown: false,
        tabBarActiveTintColor: theme.colors.accent,
        tabBarInactiveTintColor: theme.colors.textSecondary,
        tabBarStyle: {
          backgroundColor: theme.colors.card,
          borderTopColor: theme.colors.border,
          borderTopWidth: 2.5,
          minHeight: 62,
          paddingTop: 6,
          paddingBottom: 6,
        },
        tabBarLabelStyle: {
          fontSize: 12,
          fontWeight: '800',
          letterSpacing: 0.2,
        },
        tabBarItemStyle: {
          minHeight: theme.minTouchTarget,
        },
        tabBarIcon: ({ color, size, focused }) => {
          let iconName: keyof typeof Ionicons.glyphMap = 'compass-outline';
          if (route.name === 'Discover') {
            iconName = focused ? 'compass' : 'compass-outline';
          } else if (route.name === 'MyMeetups') {
            iconName = focused ? 'people' : 'people-outline';
          } else if (route.name === 'Create') {
            iconName = focused ? 'add-circle' : 'add-circle-outline';
          } else if (route.name === 'Profile') {
            iconName = focused ? 'person' : 'person-outline';
          }
          return <Ionicons name={iconName} size={size} color={color} />;
        },
      })}
    >
      <Tab.Screen
        name="Discover"
        component={DiscoverScreen}
        options={{ title: 'Discover', tabBarAccessibilityLabel: 'Discover meetups' }}
      />
      <Tab.Screen
        name="MyMeetups"
        component={MyMeetupsScreen}
        options={{ title: 'My Meetups', tabBarAccessibilityLabel: 'My Meetups' }}
      />
      <Tab.Screen
        name="Create"
        component={CreateMeetupScreen}
        options={{ title: 'Create', tabBarAccessibilityLabel: 'Create a meetup' }}
      />
      <Tab.Screen
        name="Profile"
        component={ProfileScreen}
        options={{ title: 'Profile', tabBarAccessibilityLabel: 'Profile and settings' }}
      />
    </Tab.Navigator>
  );
}

export function RootNavigator() {
  const { isAuthenticated, preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const navTheme: NavTheme = theme.isDark
    ? {
        ...DarkTheme,
        colors: {
          ...DarkTheme.colors,
          primary: theme.colors.accent,
          background: theme.colors.background,
          card: theme.colors.card,
          text: theme.colors.text,
          border: theme.colors.border,
          notification: theme.colors.accent,
        },
      }
    : {
        ...DefaultTheme,
        colors: {
          ...DefaultTheme.colors,
          primary: theme.colors.accent,
          background: theme.colors.background,
          card: theme.colors.card,
          text: theme.colors.text,
          border: theme.colors.border,
          notification: theme.colors.accent,
        },
      };

  const sharedHeaderOptions = {
    headerStyle: { backgroundColor: theme.colors.card },
    headerTintColor: theme.colors.text,
    headerShadowVisible: false,
    headerBackTitle: 'Back',
  };

  return (
    <NavigationContainer theme={navTheme}>
      {isAuthenticated ? (
        <RootStack.Navigator screenOptions={sharedHeaderOptions}>
          <RootStack.Screen
            name="MainTabs"
            component={MainTabs}
            options={{ headerShown: false }}
          />
          <RootStack.Screen
            name="MeetupDetails"
            component={MeetupDetailsScreen}
            options={{ title: 'Meetup details' }}
          />
          <RootStack.Screen
            name="MeetupRoom"
            component={MeetupRoomScreen}
            options={{ title: 'Meetup room' }}
          />
          <RootStack.Screen
            name="JoinRequests"
            component={JoinRequestsScreen}
            options={{ title: 'Join requests' }}
          />
        </RootStack.Navigator>
      ) : (
        <AuthStack.Navigator screenOptions={{ headerShown: false }}>
          <AuthStack.Screen name="Login" component={LoginScreen} />
          <AuthStack.Screen name="SignUp" component={SignUpScreen} />
        </AuthStack.Navigator>
      )}
    </NavigationContainer>
  );
}
