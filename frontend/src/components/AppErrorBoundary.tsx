import type { ErrorInfo, ReactNode } from "react";
import { Component } from "react";
import { clearError, reportError } from "../lib/errorStore";
import RecoveryScreen from "./RecoveryScreen";

export default class AppErrorBoundary extends Component<
  { children: ReactNode },
  { error: Error | null }
> {
  state: { error: Error | null } = { error: null };

  static getDerivedStateFromError(error: Error) {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    reportError(error, "render");
    if (info.componentStack) console.error(info.componentStack);
  }

  private reset = () => {
    clearError();
    this.setState({ error: null });
  };

  render() {
    if (this.state.error) {
      return <RecoveryScreen error={this.state.error} onGoHome={this.reset} />;
    }
    return this.props.children;
  }
}
