import { useCallback, useEffect, useState } from "react";
import { useOutletContext } from "react-router-dom";
import CustomerOverview from "../components/home/CustomerOverview";
import FeatureCards from "../components/home/FeatureCards";
import FilterPanel from "../components/home/FilterPanel";
import Hero from "../components/home/Hero";
import QuickAccess from "../components/home/QuickAccess";
import SearchResults from "../components/home/SearchResults";

export default function Home() {
  const { searchQuery, setSearchQuery } = useOutletContext();
  const [selectedCustomer, setSelectedCustomer] = useState("all");
  const [selectedTypes, setSelectedTypes] = useState(new Set());
  const [selectedTags, setSelectedTags] = useState(new Set());
  const [allCustomers, setAllCustomers] = useState([]);
  const [allTags, setAllTags] = useState([]);
  const [results, setResults] = useState([]);
  const [loading, setLoading] = useState(true);
  const [searchError, setSearchError] = useState(null);
  const [openMessage, setOpenMessage] = useState(null);

  const loadCustomersAndTags = useCallback(() => {
    fetch("/api/customers")
      .then((response) => response.json())
      .then((data) => setAllCustomers(data.customers ?? []))
      .catch(() => {});
    fetch("/api/tags")
      .then((response) => response.json())
      .then((data) => setAllTags((data.tags ?? []).map((tag) => tag.name)))
      .catch(() => {});
  }, []);

  // Loaded once: the full customer list (for the filter dropdown and
  // resolving search-result "Kunde" links to a real customer id — documents
  // carry the customer's folder name, which matches customers.folderName
  // exactly by construction) and every known tag (for the tag filter).
  useEffect(() => {
    loadCustomersAndTags();
  }, [loadCustomersAndTags]);

  const customerByFolderName = new Map(allCustomers.map((customer) => [customer.folderName, customer]));
  function customerLink(folderName) {
    return customerByFolderName.get(folderName)?.id;
  }

  const runSearch = useCallback(
    (signal) => {
      setLoading(true);
      setSearchError(null);

      const params = new URLSearchParams();
      if (searchQuery.trim()) params.set("q", searchQuery.trim());
      if (selectedCustomer !== "all") params.set("customer", selectedCustomer);
      if (selectedTypes.size === 1) params.set("type", [...selectedTypes][0]);
      if (selectedTags.size > 0) params.set("tags", [...selectedTags].join(","));

      fetch(`/api/search?${params.toString()}`, { signal })
        .then((response) => response.json())
        .then((data) => {
          if (data.error) throw new Error(data.error);
          let docs = data.results ?? [];
          if (selectedTypes.size > 1) {
            docs = docs.filter((doc) => selectedTypes.has(doc.type));
          }
          setResults(docs);
        })
        .catch((error) => {
          if (error.name === "AbortError") return;
          setSearchError(
            error instanceof TypeError
              ? "Backend nicht erreichbar. Läuft der Go-Server auf Port 8090?"
              : error.message,
          );
        })
        .finally(() => setLoading(false));
    },
    [searchQuery, selectedCustomer, selectedTypes, selectedTags],
  );

  useEffect(() => {
    const controller = new AbortController();
    const timeout = setTimeout(() => runSearch(controller.signal), 250);
    return () => {
      controller.abort();
      clearTimeout(timeout);
    };
  }, [runSearch]);

  function handleDocumentChanged() {
    runSearch();
    loadCustomersAndTags();
  }

  function handleSelectAllTypes() {
    setSelectedTypes(new Set());
  }

  function handleSelectType(type) {
    setSelectedTypes((current) => {
      if (current.size === 1 && current.has(type)) return new Set();
      return new Set([type]);
    });
  }

  function handleToggleType(type) {
    setSelectedTypes((current) => {
      const next = new Set(current);
      if (next.has(type)) next.delete(type);
      else next.add(type);
      return next;
    });
  }

  function handleToggleTag(tag) {
    setSelectedTags((current) => {
      const next = new Set(current);
      if (next.has(tag)) next.delete(tag);
      else next.add(tag);
      return next;
    });
  }

  function handleSelectQuickTerm(term) {
    setSearchQuery(term);
    document.getElementById("suchergebnisse")?.scrollIntoView({ behavior: "smooth" });
  }

  function handleReset() {
    setSelectedCustomer("all");
    setSelectedTypes(new Set());
    setSelectedTags(new Set());
    setSearchQuery("");
  }

  async function handleOpenDocument(document) {
    setOpenMessage(null);
    try {
      const response = await fetch("/api/documents/open", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ path: document.path }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Dokument konnte nicht geöffnet werden.");
      setOpenMessage({ type: "success", text: `„${document.name}“ wird geöffnet …` });
    } catch (error) {
      setOpenMessage({ type: "error", text: error.message });
    }
    setTimeout(() => setOpenMessage(null), 5000);
  }

  return (
    <div className="flex flex-col gap-6 p-8">
      <Hero />
      <FeatureCards />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <SearchResults
            documents={results}
            loading={loading}
            error={searchError}
            customerLink={customerLink}
            selectedTypes={selectedTypes}
            onSelectAllTypes={handleSelectAllTypes}
            onSelectType={handleSelectType}
            openMessage={openMessage}
            onOpenDocument={handleOpenDocument}
            onChanged={handleDocumentChanged}
          />
        </div>

        <div className="flex flex-col gap-6">
          <FilterPanel
            customers={allCustomers}
            selectedCustomer={selectedCustomer}
            onSelectCustomer={setSelectedCustomer}
            selectedTypes={selectedTypes}
            onToggleType={handleToggleType}
            tags={allTags}
            selectedTags={selectedTags}
            onToggleTag={handleToggleTag}
            onReset={handleReset}
          />
          {allCustomers[0] && <CustomerOverview customer={allCustomers[0]} />}
          <QuickAccess onSelectTerm={handleSelectQuickTerm} />
        </div>
      </div>
    </div>
  );
}
