import { Outlet, Route, Routes } from "react-router-dom";
import MainLayout from "./components/layout/MainLayout";
import About from "./pages/About";
import CustomerDetail from "./pages/CustomerDetail";
import Customers from "./pages/Customers";
import Documents from "./pages/Documents";
import Home from "./pages/Home";
import Settings from "./pages/Settings";
import Tags from "./pages/Tags";
import Wiki from "./pages/Wiki";
import WikiArticleDetail from "./pages/WikiArticleDetail";
import WikiEditor from "./pages/WikiEditor";

export default function App() {
  return (
    <Routes>
      <Route element={<MainLayout />}>
        <Route index element={<Home />} />
        <Route path="kunden" element={<Customers />} />
        <Route path="kunden/:customerId" element={<CustomerDetail />} />
        <Route path="dokumente" element={<Documents />} />
        <Route path="tags" element={<Tags />} />
        <Route path="wissen" element={<Outlet />}>
          <Route index element={<Wiki />} />
          <Route path="neu" element={<WikiEditor />} />
          <Route path=":articleId" element={<WikiArticleDetail />} />
          <Route path=":articleId/bearbeiten" element={<WikiEditor />} />
        </Route>
        <Route path="einstellungen" element={<Settings />} />
        <Route path="ueber" element={<About />} />
      </Route>
    </Routes>
  );
}
