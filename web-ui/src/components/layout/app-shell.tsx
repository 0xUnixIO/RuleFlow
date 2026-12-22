import { Outlet, useLocation } from "react-router";
import { Toaster } from "@/components/ui/sonner";
import { Separator } from "@/components/ui/separator";
import { TooltipProvider } from "@/components/ui/tooltip";
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { AppSidebar } from "./app-sidebar";
import { currentNavItem } from "./nav";

// 侧边栏折叠状态由 SidebarProvider 写进 cookie，这里读回作为初始值
function sidebarDefaultOpen() {
  return !document.cookie.split("; ").includes("sidebar_state=false");
}

export default function AppShell() {
  const { pathname } = useLocation();
  const page = currentNavItem(pathname);

  return (
    <TooltipProvider>
      <SidebarProvider defaultOpen={sidebarDefaultOpen()}>
        <AppSidebar />
        <SidebarInset className="min-w-0">
          <header className="flex h-12 shrink-0 items-center gap-2 border-b px-4">
            <SidebarTrigger className="-ml-1" aria-label="切换侧边栏" />
            <Separator orientation="vertical" className="mr-2 my-auto h-4" />
            <Breadcrumb>
              <BreadcrumbList>
                <BreadcrumbItem className="hidden md:block">RuleFlow</BreadcrumbItem>
                {page && (
                  <>
                    <BreadcrumbSeparator className="hidden md:block" />
                    <BreadcrumbItem>
                      <BreadcrumbPage>{page.label}</BreadcrumbPage>
                    </BreadcrumbItem>
                  </>
                )}
              </BreadcrumbList>
            </Breadcrumb>
          </header>
          <div className="flex-1">
            <Outlet />
          </div>
        </SidebarInset>
        <Toaster theme="dark" position="bottom-right" richColors closeButton />
      </SidebarProvider>
    </TooltipProvider>
  );
}
